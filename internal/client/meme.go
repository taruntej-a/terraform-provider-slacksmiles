package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

const memeBaseURL = "https://meme-api.com/gimme"

type Meme struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	PostLink string `json:"postLink"`
	NSFW     bool   `json:"nsfw"`
	Spoiler  bool   `json:"spoiler"`
}

func FetchMeme(ctx context.Context, httpClient *http.Client, subreddit string) (*Meme, error) {
	reqURL := memeBaseURL
	if subreddit != "" {
		reqURL = fmt.Sprintf("%s/%s", memeBaseURL, url.PathEscape(subreddit))
	}

	const maxAttempts = 5
	for attempt := 0; attempt < maxAttempts; attempt++ {
		m, err := fetchOneMeme(ctx, httpClient, reqURL)
		if err != nil {
			return nil, err
		}
		if !m.NSFW && !m.Spoiler && m.URL != "" {
			return m, nil
		}
	}
	return nil, fmt.Errorf("could not fetch a safe meme after %d attempts", maxAttempts)
}

func fetchOneMeme(ctx context.Context, httpClient *http.Client, reqURL string) (*Meme, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting meme: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("meme API returned status %d", resp.StatusCode)
	}

	var m Meme
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("decoding meme response: %w", err)
	}
	return &m, nil
}
