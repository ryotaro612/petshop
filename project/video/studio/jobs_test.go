package studio

import (
	"testing"
)

func TestJobKeepsRunpodAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.generated(t)
	answer := f.runpod.Complete(0.3)

	f.worker.Poll(t.Context())

	var response string
	if err := f.db.Get(&response, "SELECT response FROM wan25_jobs WHERE video_job_id = ?", id); err != nil {
		t.Fatal(err)
	}
	if response != answer {
		t.Errorf("after the job completed: response %s, want Runpod's raw answer, which carries the cost", response)
	}
}

func TestJobFailsWhenForgotten(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.generated(t)
	// Runpod answers 404 for a job it no longer keeps.
	f.runpod.Answer("")

	f.worker.Poll(t.Context())

	var got struct {
		Response string `db:"response"`
		Failed   bool   `db:"failed"`
	}
	err := f.db.Get(&got, `SELECT w.response, EXISTS (SELECT 1 FROM finished_video_jobs f WHERE f.video_job_id = w.video_job_id AND f.succeeded = 0) AS failed
		FROM wan25_jobs w WHERE w.video_job_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	// The response keeps only what Runpod sent: /run's answer.
	if !got.Failed || got.Response != `{"id": "job-1", "status": "IN_QUEUE"}` {
		t.Errorf("after Runpod forgot the job: failed %v, response %s; want a failure row and /run's answer kept", got.Failed, got.Response)
	}
}
