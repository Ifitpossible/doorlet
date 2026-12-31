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
	if chosen := os.Getenv("DOORLET_SESSION"); chosen != "" {
		return chosen, nil
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, "doorlet", "session.json"), err
}

// post sends the body and returns the reply.
func post(target, token string, body []byte) ([]byte, error) {
	request, err := http.NewRequest("POST", target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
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
		return nil, err
	}
	defer reply.Body.Close()
	data, err := io.ReadAll(io.LimitReader(reply.Body, maxReply))
	switch {
	case err != nil:
		return nil, err
	case reply.StatusCode == http.StatusOK:
		return data, nil
	case reply.StatusCode == http.StatusForbidden && token != "":
		return nil, errors.New("waiting: the number has not been typed on the computer yet")
	case reply.StatusCode == http.StatusForbidden:
		return nil, errors.New("the code was refused: it is wrong, expired or already used. If the person has just typed it once, somebody else may have used it: they should press Ctrl+C and start again")
	case token != "" && (reply.StatusCode == http.StatusBadRequest || reply.StatusCode == http.StatusNotFound):
		return nil, errors.New(strings.TrimSpace(string(data)))
	}
	return nil, fmt.Errorf("refused: HTTP %d", reply.StatusCode)
}

// baseOf checks an address before the code or the token goes there.
func baseOf(address string) (string, error) {
	target, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	if target.Scheme != "https" && target.Hostname() != "127.0.0.1" {
		return "", errors.New("the URL must use https")
	}
	return target.Scheme + "://" + target.Host, nil
}

func pair(address string, input io.Reader) error {
	base, err := baseOf(address)
	if err != nil {
		return err
	}
	code, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	if strings.TrimSpace(code) == "" {
		return errors.New("no code arrived: give the code on that computer's screen on standard input")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	number := fmt.Sprintf("%06d", n)
	var reply struct{ Token string }
	request, err := json.Marshal(object{"code": code, "number": number})
	if err != nil {
		return err
	}
	answered, err := post(base+"/pair", "", request)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(answered, &reply); err != nil {
		return err
	}
	if reply.Token == "" {
		return errors.New("the computer sent no token")
	}
	if err := save(session{base, reply.Token}); err != nil {
		return err
	}
	fmt.Printf("The code was accepted. Now the person must type this number on their computer: %s\n", number)
	fmt.Println("After that: doorlet call run_command 'TEXT', or call list_files if they share only a folder.")
	return nil
}

func save(saved session) error {
	file, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(saved)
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
	return errors.Join(err, out.Close())
}

func load() (saved session, err error) {
	file, err := sessionFile()
	if err != nil {
		return saved, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return saved, errors.New("not paired yet")
	}
	return saved, json.Unmarshal(data, &saved)
}

// moved goes on with the same token at a new address.
func moved(address string) error {
	saved, err := load()
	if err != nil {
		return err
	}
	if saved.URL, err = baseOf(address); err != nil {
		return err
	}
	return save(saved)
}

// call uses one tool. The argument "-" reads it from standard input.
func call(name, argument string, input io.Reader) error {
	saved, err := load()
	if err != nil {
		return err
	}
	if argument == "-" {
		data, err := io.ReadAll(input)
		if err != nil {
			return err
		}
		argument = string(data)
	}
	reply, err := post(saved.URL+"/tool/"+url.PathEscape(name), saved.Token, []byte(argument))
	if err != nil {
		return err
	}
	fmt.Print(clean(strings.ReplaceAll(string(reply), "\r\n", "\n"))) // Windows files.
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
