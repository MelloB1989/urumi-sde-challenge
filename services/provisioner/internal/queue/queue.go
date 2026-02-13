package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"provisioner/internal/models"
	"time"

	"github.com/MelloB1989/karma/utils"
	"github.com/redis/go-redis/v9"
)

const (
	queueKey         = "provision:queue"
	processingKey    = "provision:processing"
	deadLetterKey    = "provision:dead_letter"
	lockPrefix       = "provision:lock:"
	idempotentPrefix = "provision:idempotent:"
	jobPrefix        = "provision:job:"
	logsPrefix       = "provision:logs:"

	lockTTL        = 15 * time.Minute
	idempotentTTL  = 10 * time.Minute
	jobTTL         = 24 * time.Hour
	logsTTL        = 1 * time.Hour
	maxRetries     = 3
	dequeueTimeout = 5 * time.Second
)

type Queue struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Queue {
	return &Queue{rdb: rdb}
}

func NewFromKarma() *Queue {
	return &Queue{rdb: utils.RedisConnect()}
}

func (q *Queue) Enqueue(ctx context.Context, job *models.ProvisionJob) error {
	idempotentKey := idempotentPrefix + job.StoreID + ":" + string(job.Action)
	set, err := q.rdb.SetNX(ctx, idempotentKey, job.ID, idempotentTTL).Result()
	if err != nil {
		return fmt.Errorf("failed to check idempotency: %w", err)
	}
	if !set {
		existingID, _ := q.rdb.Get(ctx, idempotentKey).Result()
		return fmt.Errorf("duplicate job for store %s action %s (existing job: %s)", job.StoreID, job.Action, existingID)
	}

	if job.ID == "" {
		job.ID = utils.GenerateID()
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}

	data, err := json.Marshal(job)
	if err != nil {
		q.rdb.Del(ctx, idempotentKey)
		return fmt.Errorf("failed to marshal job: %w", err)
	}

	pipe := q.rdb.Pipeline()
	pipe.Set(ctx, jobPrefix+job.ID, data, jobTTL)
	pipe.LPush(ctx, queueKey, job.ID)
	_, err = pipe.Exec(ctx)
	if err != nil {
		q.rdb.Del(ctx, idempotentKey)
		return fmt.Errorf("failed to enqueue job: %w", err)
	}

	return nil
}

func (q *Queue) Dequeue(ctx context.Context) (*models.ProvisionJob, error) {
	result, err := q.rdb.BRPopLPush(ctx, queueKey, processingKey, dequeueTimeout).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to dequeue: %w", err)
	}

	jobID := result
	job, err := q.getJob(ctx, jobID)
	if err != nil {
		q.rdb.LRem(ctx, processingKey, 1, jobID)
		return nil, fmt.Errorf("failed to get job %s: %w", jobID, err)
	}

	lockKey := lockPrefix + job.StoreID
	acquired, err := q.rdb.SetNX(ctx, lockKey, job.ID, lockTTL).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock for store %s: %w", job.StoreID, err)
	}
	if !acquired {
		q.rdb.LRem(ctx, processingKey, 1, jobID)
		q.rdb.LPush(ctx, queueKey, jobID)
		return nil, nil
	}

	return job, nil
}

func (q *Queue) Complete(ctx context.Context, jobID, storeID string) error {
	pipe := q.rdb.Pipeline()
	pipe.LRem(ctx, processingKey, 1, jobID)
	pipe.Del(ctx, lockPrefix+storeID)
	pipe.Del(ctx, jobPrefix+jobID)

	idempotentPattern := idempotentPrefix + storeID + ":*"
	keys, _ := q.rdb.Keys(ctx, idempotentPattern).Result()
	for _, k := range keys {
		pipe.Del(ctx, k)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to complete job %s: %w", jobID, err)
	}
	return nil
}

func (q *Queue) Fail(ctx context.Context, job *models.ProvisionJob, reason string) error {
	job.Attempts++

	pipe := q.rdb.Pipeline()
	pipe.LRem(ctx, processingKey, 1, job.ID)
	pipe.Del(ctx, lockPrefix+job.StoreID)

	if job.Attempts < maxRetries {
		data, err := json.Marshal(job)
		if err != nil {
			return fmt.Errorf("failed to marshal job for retry: %w", err)
		}
		pipe.Set(ctx, jobPrefix+job.ID, data, jobTTL)
		pipe.LPush(ctx, queueKey, job.ID)
		log.Printf("job %s failed (attempt %d/%d): %s — requeueing", job.ID, job.Attempts, maxRetries, reason)
	} else {
		failData, _ := json.Marshal(map[string]any{
			"job":    job,
			"reason": reason,
			"time":   time.Now(),
		})
		pipe.LPush(ctx, deadLetterKey, string(failData))
		pipe.Del(ctx, jobPrefix+job.ID)

		idempotentPattern := idempotentPrefix + job.StoreID + ":*"
		keys, _ := q.rdb.Keys(ctx, idempotentPattern).Result()
		for _, k := range keys {
			pipe.Del(ctx, k)
		}
		log.Printf("job %s exhausted retries (%d): %s — moved to dead letter", job.ID, maxRetries, reason)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to handle job failure: %w", err)
	}
	return nil
}

func (q *Queue) RecoverStaleJobs(ctx context.Context) (int, error) {
	jobIDs, err := q.rdb.LRange(ctx, processingKey, 0, -1).Result()
	if err != nil {
		return 0, fmt.Errorf("failed to list processing jobs: %w", err)
	}

	recovered := 0
	for _, jobID := range jobIDs {
		job, err := q.getJob(ctx, jobID)
		if err != nil {
			q.rdb.LRem(ctx, processingKey, 1, jobID)
			recovered++
			continue
		}

		lockKey := lockPrefix + job.StoreID
		exists, _ := q.rdb.Exists(ctx, lockKey).Result()
		if exists == 0 {
			q.rdb.LRem(ctx, processingKey, 1, jobID)
			job.Attempts++
			if job.Attempts < maxRetries {
				data, _ := json.Marshal(job)
				q.rdb.Set(ctx, jobPrefix+job.ID, data, jobTTL)
				q.rdb.LPush(ctx, queueKey, job.ID)
				log.Printf("recovered stale job %s (attempt %d)", job.ID, job.Attempts)
			} else {
				failData, _ := json.Marshal(map[string]any{
					"job":    job,
					"reason": "recovered after worker restart, max retries exceeded",
					"time":   time.Now(),
				})
				q.rdb.LPush(ctx, deadLetterKey, string(failData))
				q.rdb.Del(ctx, jobPrefix+job.ID)
				log.Printf("moved stale job %s to dead letter after recovery", job.ID)
			}
			recovered++
		}
	}

	return recovered, nil
}

func (q *Queue) AppendLog(ctx context.Context, storeID string, entry string) error {
	logKey := logsPrefix + storeID
	timestamped := fmt.Sprintf("[%s] %s", time.Now().Format(time.RFC3339), entry)
	pipe := q.rdb.Pipeline()
	pipe.RPush(ctx, logKey, timestamped)
	pipe.Expire(ctx, logKey, logsTTL)
	_, err := pipe.Exec(ctx)
	return err
}

func (q *Queue) GetLogs(ctx context.Context, storeID string) ([]string, error) {
	return q.rdb.LRange(ctx, logsPrefix+storeID, 0, -1).Result()
}

func (q *Queue) GetLogsSince(ctx context.Context, storeID string, start int64) ([]string, error) {
	return q.rdb.LRange(ctx, logsPrefix+storeID, start, -1).Result()
}

func (q *Queue) QueueLength(ctx context.Context) (int64, error) {
	return q.rdb.LLen(ctx, queueKey).Result()
}

func (q *Queue) ProcessingLength(ctx context.Context) (int64, error) {
	return q.rdb.LLen(ctx, processingKey).Result()
}

func (q *Queue) ExtendLock(ctx context.Context, storeID string) error {
	return q.rdb.Expire(ctx, lockPrefix+storeID, lockTTL).Err()
}

func (q *Queue) IsLocked(ctx context.Context, storeID string) (bool, error) {
	exists, err := q.rdb.Exists(ctx, lockPrefix+storeID).Result()
	return exists > 0, err
}

func (q *Queue) getJob(ctx context.Context, jobID string) (*models.ProvisionJob, error) {
	data, err := q.rdb.Get(ctx, jobPrefix+jobID).Result()
	if err != nil {
		return nil, fmt.Errorf("job %s not found: %w", jobID, err)
	}
	var job models.ProvisionJob
	if err := json.Unmarshal([]byte(data), &job); err != nil {
		return nil, fmt.Errorf("failed to unmarshal job %s: %w", jobID, err)
	}
	return &job, nil
}

func (q *Queue) Client() *redis.Client {
	return q.rdb
}
