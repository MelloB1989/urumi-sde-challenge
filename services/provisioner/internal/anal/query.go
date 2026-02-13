package anal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/MelloB1989/karma/config"
)

// PostHogQueryClient handles PostHog Query API requests
type PostHogQueryClient struct {
	apiKey   string
	endpoint string
	client   *http.Client
}

// NewPostHogQueryClient creates a new PostHog query client
func NewPostHogQueryClient() *PostHogQueryClient {
	return &PostHogQueryClient{
		apiKey:   config.GetEnvRaw("POSTHOG_PERSONAL_API_KEY"),
		endpoint: config.GetEnvRaw("POSTHOG_ENDPOINT"),
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type ErrorEvent struct {
	Event      string         `json:"event"`
	Properties map[string]any `json:"properties"`
	Timestamp  string         `json:"timestamp"`
	UserID     string         `json:"user_id"`
}

func (c *PostHogQueryClient) fetchRecentErrors() []ErrorEvent {
	errorEvents := []string{
		"$exception",
		string(SERVER_ERROR),
		string(SERVER_ERROR_500),
		string(BAD_REQUEST_400),
		string(UNAUTHORIZED_401),
		string(DB_CONNECTION_ISSUE),
	}

	eventList := ""
	for i, e := range errorEvents {
		if i > 0 {
			eventList += ", "
		}
		eventList += fmt.Sprintf("'%s'", e)
	}

	query := map[string]any{
		"query": map[string]any{
			"kind": "HogQLQuery",
			"query": fmt.Sprintf(`
				SELECT event, properties, timestamp, distinct_id
				FROM events
				WHERE event IN (%s)
				AND timestamp > now() - INTERVAL 7 DAY
				ORDER BY timestamp DESC
				LIMIT 50
			`, eventList),
		},
	}

	body, err := json.Marshal(query)
	if err != nil {
		fmt.Printf("PostHog fetchRecentErrors: failed to marshal query: %v\n", err)
		return []ErrorEvent{}
	}

	req, err := http.NewRequest("POST", c.endpoint+"/api/projects/@current/query/", bytes.NewBuffer(body))
	if err != nil {
		fmt.Printf("PostHog fetchRecentErrors: failed to create request: %v\n", err)
		return []ErrorEvent{}
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		fmt.Printf("PostHog fetchRecentErrors: failed to execute request: %v\n", err)
		return []ErrorEvent{}
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("PostHog fetchRecentErrors: API returned status %d: %s\n", resp.StatusCode, string(bodyBytes))
		return []ErrorEvent{}
	}

	var response struct {
		Results [][]any `json:"results"`
	}

	if err := json.Unmarshal(bodyBytes, &response); err != nil {
		fmt.Printf("PostHog fetchRecentErrors: failed to decode response: %v\n", err)
		return []ErrorEvent{}
	}

	results := make([]ErrorEvent, 0, len(response.Results))
	for _, row := range response.Results {
		if len(row) >= 4 {
			event, _ := row[0].(string)
			props, _ := row[1].(map[string]any)
			timestamp, _ := row[2].(string)
			userId, _ := row[3].(string)

			results = append(results, ErrorEvent{
				Event:      event,
				Properties: props,
				Timestamp:  timestamp,
				UserID:     userId,
			})
		}
	}

	return results
}
