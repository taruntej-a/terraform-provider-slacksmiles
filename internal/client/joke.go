package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const jokeBaseURL = "https://v2.jokeapi.dev/joke"

type jokeResponse struct {
	Error    bool   `json:"error"`
	Message  string `json:"message"`
	Type     string `json:"type"`
	Joke     string `json:"joke"`
	Setup    string `json:"setup"`
	Delivery string `json:"delivery"`
}

func FetchJoke(ctx context.Context, httpClient *http.Client, category string) (string, error) {
	if category == "" {
		category = "Any"
	}

	endpoint := fmt.Sprintf("%s/%s", jokeBaseURL, url.PathEscape(category))
	q := url.Values{}
	q.Set("blacklistFlags", "nsfw,religious,political,racist,sexist,explicit")
	q.Set("type", "single,twopart")
	reqURL := endpoint + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting joke: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("joke API returned status %d", resp.StatusCode)
	}

	var jr jokeResponse
	if err := json.NewDecoder(resp.Body).Decode(&jr); err != nil {
		return "", fmt.Errorf("decoding joke response: %w", err)
	}
	if jr.Error {
		return "", fmt.Errorf("joke API error: %s", jr.Message)
	}

	switch jr.Type {
	case "single":
		return jr.Joke, nil
	case "twopart":
		return strings.TrimSpace(jr.Setup + "\n" + jr.Delivery), nil
	default:
		return "", fmt.Errorf("unexpected joke type %q", jr.Type)
	}
}

func DefaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}
