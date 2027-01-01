package ai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CursorURL is the public service of Cursor for API keys.
const CursorURL = "https://api.cursor.com"

// Client talks to Cursor. A conversation is an agent without a repository, and
// each question is one run of it.
type Client struct {
	Base string
	Key  string
	// Quiet is how long an open answer may send nothing before it is opened again.
	Quiet time.Duration
}

var web = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Problem is an answer of the service that is not a success.
type Problem struct {
	Status int
	Code   string
	Text   string
}

func (p *Problem) Error() string { return p.Text }

func (c *Client) send(ctx context.Context, method, path string, body any, head map[string]string) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, c.Base+path, r)
	if err != nil {
		return nil, err
	}
	q.Header.Set("Authorization", "Bearer "+c.Key)
	if body != nil {
		q.Header.Set("Content-Type", "application/json")
	}
	for k, v := range head {
		q.Header.Set(k, v)
	}
	res, err := web.Do(q)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, fmt.Errorf("Cursor could not be reached: %w", err)
	}
	if res.StatusCode/100 == 2 {
		return res, nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	return nil, problem(res, b)
}

func problem(res *http.Response, b []byte) error {
	var e struct {
		Error         json.RawMessage
		Code, Message string
	}
	json.Unmarshal(b, &e)
	var in struct{ Code, Message string }
	if json.Unmarshal(e.Error, &in) == nil && in.Code+in.Message != "" {
		e.Code, e.Message = in.Code, in.Message
	}
	p := &Problem{Status: res.StatusCode, Code: e.Code}
	switch {
	case res.StatusCode == 499 || bytes.Contains(b, []byte("Kaspersky")):
		p.Text = "Kaspersky on this PC blocks Cursor's address. Ask IT to allow api.cursor.com"
	case res.StatusCode == 401:
		p.Text = "Cursor did not accept the key. Check it in the AI settings"
	case e.Code == "usage_limit_exceeded":
		p.Text = "The usage limit of the Cursor account is reached"
	case res.StatusCode == 429:
		p.Text = "Too many questions at the moment"
		if s := res.Header.Get("Retry-After"); s != "" {
			p.Text += ". Try again in " + s + " seconds"
		}
	case e.Code == "agent_busy":
		p.Text = "The last answer has not ended yet. Try again in a moment"
	case res.StatusCode == 404 || e.Code == "agent_archived":
		p.Text = "Cursor no longer has this conversation. Start a new question"
	case res.StatusCode == 403:
		p.Text = "This key may not ask questions through Cursor"
	default:
		p.Text = fmt.Sprintf("Cursor answered with status %d", res.StatusCode)
	}
	if m := strings.TrimSpace(e.Message); m != "" && res.StatusCode != 401 && res.StatusCode != 499 {
		p.Text += ". Cursor says: " + m
	}
	return p
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	res, err := c.send(ctx, method, path, body, nil)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("Cursor did not answer in time")
		}
		return err
	}
	defer res.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out); err != nil {
		return fmt.Errorf("Cursor's answer could not be read: %w", err)
	}
	return nil
}

type Model struct {
	ID   string `json:"id"`
	Name string `json:"displayName"`
}

// Check tries the key and gives its name and the models it can use. It asks no question.
func (c *Client) Check(ctx context.Context) (string, []Model, error) {
	var me struct{ APIKeyName string }
	if err := c.call(ctx, "GET", "/v1/me", nil, &me); err != nil {
		return "", nil, err
	}
	var l struct{ Items []Model }
	err := c.call(ctx, "GET", "/v1/models", nil, &l)
	return me.APIKeyName, l.Items, err
}

// NewID makes the name of a conversation. It is chosen here, so a conversation
// can be deleted even when the answer to its creation never arrived.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("bc-%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Delete removes a conversation from Cursor. One that is not there is fine.
func (c *Client) Delete(ctx context.Context, id string) error {
	err := c.call(ctx, "DELETE", "/v1/agents/"+id, nil, nil)
	var p *Problem
	if errors.As(err, &p) && p.Status == 404 {
		return nil
	}
	return err
}

type run struct{ ID, Status, Result string }

func (r run) ended() bool {
	return r.Status == "FINISHED" || r.Status == "ERROR" || r.Status == "CANCELLED" || r.Status == "EXPIRED"
}

// Ask sends one question and waits for the whole answer. on gets the text so
// far and what is happening. made tells that the conversation exists at Cursor.
func (c *Client) Ask(ctx context.Context, id string, first bool, model, text string, on func(text, state string)) (answer string, made bool, err error) {
	on("", "starting")
	body := map[string]any{"prompt": map[string]string{"text": text}}
	if model != "" {
		body["model"] = map[string]string{"id": model}
	}
	var r struct{ Run run }
	if first {
		body["agentId"], body["name"] = id, "Question"
		err = c.call(ctx, "POST", "/v1/agents", body, &r)
	} else {
		err = c.call(ctx, "POST", "/v1/agents/"+id+"/runs", body, &r)
	}
	if err != nil {
		return "", !first, err
	}
	answer, err = c.follow(ctx, id, r.Run.ID, on)
	if err != nil {
		// Stopped, too late or lost: it must not go on and cost more.
		end, stop := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
		defer stop()
		c.call(end, "POST", "/v1/agents/"+id+"/runs/"+r.Run.ID+"/cancel", nil, nil)
	}
	return answer, true, err
}

// follow reads the answer while it is written, and connects again when the line breaks.
func (c *Client) follow(ctx context.Context, id, runID string, on func(text, state string)) (string, error) {
	path := "/v1/agents/" + id + "/runs/" + runID
	var text, last string
	for try := 0; ; try++ {
		before := last
		r, err := c.stream(ctx, path+"/stream", &text, &last, on)
		if ctx.Err() != nil {
			return text, ctx.Err()
		}
		if !r.ended() { // the line broke, or the end was not told
			var now run
			if e := c.call(ctx, "GET", path, nil, &now); e == nil && now.ended() {
				r = now
			} else if e != nil && err == nil {
				err = e
			}
		}
		if ctx.Err() != nil {
			return text, ctx.Err()
		}
		if r.ended() {
			if r.Result != "" {
				text = r.Result
			}
			switch {
			case r.Status == "FINISHED" && text == "":
				return "", errors.New("Cursor finished without an answer")
			case r.Status == "FINISHED":
				return text, nil
			}
			if err != nil {
				return text, err
			}
			return text, fmt.Errorf("Cursor ended without finishing the answer (%s)", strings.ToLower(r.Status))
		}
		if last != before {
			try = 0
		}
		if try >= 4 {
			if err == nil {
				err = errors.New("the connection to Cursor was lost")
			}
			return text, err
		}
		select {
		case <-ctx.Done():
			return text, ctx.Err()
		case <-time.After(time.Duration(try+1) * time.Second):
		}
	}
}

func (c *Client) stream(ctx context.Context, path string, text, last *string, on func(text, state string)) (r run, err error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	quiet := c.Quiet
	if quiet == 0 {
		quiet = 90 * time.Second
	}
	guard := time.AfterFunc(quiet, stop)
	defer guard.Stop()
	head := map[string]string{"Accept": "text/event-stream"}
	if *last != "" {
		head["Last-Event-ID"] = *last
	} else {
		*text = "" // it begins again from the start
	}
	res, err := c.send(ctx, "GET", path, nil, head)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	in := bufio.NewReader(res.Body)
	var event, id string
	var data []string
	for {
		line, e := in.ReadString('\n')
		guard.Reset(quiet)
		line = strings.TrimRight(line, "\r\n")
		if k, v, _ := strings.Cut(line, ":"); line != "" {
			v = strings.TrimPrefix(v, " ")
			switch k {
			case "event":
				event = v
			case "id":
				id = v
			case "data":
				data = append(data, v)
			}
		} else if event != "" && e == nil { // an empty line ends the event; half an event does not count
			var d struct{ Text, Status, Name, Code, Message string }
			json.Unmarshal([]byte(strings.Join(data, "\n")), &d)
			if id != "" {
				*last = id
			}
			switch event {
			case "assistant":
				*text += d.Text
				on(*text, "writing")
			case "thinking":
				on(*text, "thinking")
			case "tool_call":
				on(*text, "working")
			case "status":
				r.Status = d.Status
			case "result":
				return run{Status: d.Status, Result: d.Text}, nil
			case "error":
				if d.Message == "" {
					d.Message = d.Code
				}
				return r, errors.New("Cursor stopped: " + d.Message)
			case "done":
				return r, nil
			}
			event, id, data = "", "", nil
		}
		if e != nil {
			return r, nil
		}
	}
}
