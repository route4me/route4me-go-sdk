package addressbook

import (
	"errors"
	"net/http"
	"net/url"
	"sync"
)

// ContactDeletionBatch describes the result for ids[Offset:Offset+Count].
// A 202 response records a queued job. A 200 response retains its returned
// status, including false or a missing status. Err holds a request failure.
type ContactDeletionBatch struct {
	Offset int
	Count  int
	Result *DeletionResult
	Err    error
}

type contactBatchRequestError struct{ cause *url.Error }

func (e *contactBatchRequestError) Error() string { return "addressbook: batch removal request failed" }
func (e *contactBatchRequestError) Unwrap() error { return e.cause }
func (e *contactBatchRequestError) Timeout() bool { return e.cause.Timeout() }

// DeleteByIDsInBatches submits the supplied contact IDs in batches of at most
// batchSize with at most workers simultaneous requests. Both limits must be
// positive. Empty input returns an empty result without sending a request.
//
// The method preserves input order and duplicates within each batch. It
// returns outcomes in input order even when requests finish out of order.
// Each batch is submitted once, including after a different batch fails.
// Redirects are refused and queued jobs are returned without polling.
// On a request failure the method returns all batch outcomes and the first
// request error in input order. Inspect Result.Status and StatusCode to
// distinguish an immediate acknowledgment from an accepted job.
func (s *V5Service) DeleteByIDsInBatches(ids []int64, batchSize, workers int) ([]ContactDeletionBatch, error) {
	if batchSize <= 0 || workers <= 0 {
		return nil, errors.New("addressbook: batch size and worker count must be positive")
	}
	if len(ids) == 0 {
		return []ContactDeletionBatch{}, nil
	}
	count := 1 + (len(ids)-1)/batchSize
	outcomes := make([]ContactDeletionBatch, count)
	sdkClient := *s.Client
	configured := sdkClient.Client
	sdkClient.Client = &http.Client{
		Transport:     configured.Transport,
		Jar:           configured.Jar,
		Timeout:       configured.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	batchService := V5Service{Client: &sdkClient}
	submit := func(i int) {
		start := i * batchSize
		size := len(ids) - start
		if size > batchSize {
			size = batchSize
		}
		result, err := batchService.DeleteByIDs(ids[start : start+size])
		var transportErr *url.Error
		if errors.As(err, &transportErr) {
			err = &contactBatchRequestError{cause: transportErr}
		}
		outcomes[i] = ContactDeletionBatch{Offset: start, Count: size, Result: result, Err: err}
	}
	if workers > count {
		workers = count
	}
	if workers == 1 {
		for i := range outcomes {
			submit(i)
		}
	} else {
		jobs := make(chan int)
		var group sync.WaitGroup
		group.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer group.Done()
				for index := range jobs {
					submit(index)
				}
			}()
		}
		for i := range outcomes {
			jobs <- i
		}
		close(jobs)
		group.Wait()
	}
	for i := range outcomes {
		if outcomes[i].Err != nil {
			return outcomes, outcomes[i].Err
		}
	}
	return outcomes, nil
}
