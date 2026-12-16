package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const DefaultURL = "http://inverter.djnitehawk.com"

var ErrMissing = errors.New("no data for this day")

type Client struct {
	BaseURL string
	http    *http.Client
}

func New(address string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("Enter an HTTP or HTTPS server URL without credentials, query or fragment")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 10 * time.Second
	// The settings GET is a write. Use fresh HTTP/1 connections so the
	// transport cannot replay it on a broken pooled connection or HTTP/2 reset.
	transport.DisableKeepAlives = true
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)
	return &Client{strings.TrimRight(u.String(), "/"), &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) open(ctx context.Context, path string, body []byte) (io.ReadCloser, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+"/api/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Cache-Control", "no-store")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res.Body, nil
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		if path == "bms-status" {
			return nil, errors.New("BMS disconnected")
		}
		if strings.HasPrefix(path, "pv-log/") {
			return nil, ErrMissing
		}
	}
	// A failed stream may never finish its error body.
	if path == "status" || path == "bms-status" {
		return nil, errors.New(res.Status)
	}
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
	return nil, fmt.Errorf("%s %s", res.Status, strings.TrimSpace(string(msg)))
}

func (c *Client) request(ctx context.Context, path string, body []byte, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := c.open(ctx, path, body)
	if err != nil {
		return err
	}
	defer r.Close()
	if result == nil {
		return nil
	}
	const maxResponse = 2 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxResponse+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponse {
		return errors.New("response too large")
	}
	return json.Unmarshal(data, result)
}

func (c *Client) Day(ctx context.Context, date time.Time) (PVDay, error) {
	var day PVDay
	err := c.request(ctx, fmt.Sprintf("pv-log/get-pv-for-day/%d", DayNumber(date)), nil, &day)
	if err == nil && (day.DayName == "" || len(day.WattPeaks) == 0) {
		err = ErrMissing
	}
	return day, err
}

func (c *Client) WatchStatus(ctx context.Context, update func(InverterStatus, error)) {
	watch(ctx, c, "status", update)
}

func (c *Client) WatchBMS(ctx context.Context, update func(BMSStatus, error)) {
	watch(ctx, c, "bms-status", update)
}

type reading interface{ valid() bool }

func watch[T reading](ctx context.Context, c *Client, path string, update func(T, error)) {
	delay := time.Second
	for ctx.Err() == nil {
		err := stream(ctx, c, path, func(v T) {
			delay = time.Second
			update(v, nil)
		})
		if ctx.Err() != nil {
			return
		}
		var zero T
		update(zero, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			delay = min(2*delay, 30*time.Second)
		}
	}
}

func stream[T reading](parent context.Context, c *Client, path string, update func(T)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	r, err := c.open(ctx, path, nil)
	if err != nil {
		return err
	}
	defer r.Close()
	// A silent socket is stale even when the server never closes the array.
	const idle = 15 * time.Second
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	dec := json.NewDecoder(r)
	start, err := dec.Token()
	if err != nil {
		return err
	}
	if start != json.Delim('[') {
		return errors.New("expected a readings array")
	}
	for dec.More() {
		var reading T
		if err := dec.Decode(&reading); err != nil {
			return err
		}
		if !reading.valid() {
			return errors.New("missing reading")
		}
		timer.Reset(idle)
		update(reading)
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	return errors.New("stream ended")
}
