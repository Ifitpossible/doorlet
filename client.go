package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The side where the AI is. The token stays in a private file, never printed.
type session struct{ URL, Token string }

const maxReply = 4 << 20

func sessionFile() (string, error) {
	if chosen := os.Getenv("POCKETLINK_SESSION"); chosen != "" {
		return chosen, nil
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, "pocketlink", "session.json"), err
}

func post(target, token string, body, into any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequest("POST", target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{
		Timeout: time.Minute,
		// A redirect could aim the code, the token or this request elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	reply, err := client.Do(request)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	switch reply.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(reply.Body, maxReply)).Decode(into)
	case http.StatusForbidden:
		if token != "" {
			return errors.New("waiting: the number has not been typed on the computer yet")
		}
		return errors.New("the code was refused: it is wrong, expired or already used. If the person has just typed it once, somebody else may have used it: they should press Ctrl+C and start again")
	}
	return fmt.Errorf("refused: HTTP %d", reply.StatusCode)
}

func pair(address string, input io.Reader) error {
	target, err := url.Parse(address)
	if err != nil {
		return err
	}
	if target.Scheme != "https" && target.Hostname() != "127.0.0.1" {
		return errors.New("the URL must use https")
	}
	code, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	base := target.Scheme + "://" + target.Host
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	number := fmt.Sprintf("%06d", n)
	var reply struct{ Token string }
	if err := post(base+"/pair", "", object{"code": code, "number": number}, &reply); err != nil {
		return err
	}
	if reply.Token == "" {
		return errors.New("the computer sent no token")
	}
	file, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(session{base, reply.Token})
	if err != nil {
		return err
	}
	// Always a new file, so nobody else can own or be reading it.
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	fmt.Printf("The code was accepted. Now the person must type this number on their computer: %s\n", number)
	return nil
}

func call(name, arguments string) error {
	if !json.Valid([]byte(arguments)) {
		return errors.New("the arguments must be a JSON object")
	}
	file, err := sessionFile()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return errors.New("not paired yet")
	}
	var saved session
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	var reply struct {
		Error  *struct{ Message string }
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	request := object{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": object{"name": name, "arguments": json.RawMessage(arguments)}}
	if err := post(saved.URL+"/mcp", saved.Token, request, &reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return errors.New(reply.Error.Message)
	}
	text := ""
	for _, part := range reply.Result.Content {
		text += part.Text
	}
	if reply.Result.IsError {
		return errors.New(text)
	}
	fmt.Println(clean(strings.ReplaceAll(text, "\r\n", "\n"))) // Windows files.
	return nil
}

// forget deletes the saved token.
func forget() error {
	file, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
