package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
)

type Color string

const (
	Red  Color = "RED"
	Blue Color = "BLUE"
)

type Base struct {
	CreatedAt string `json:"createdAt"`
}

type Widget struct {
	Base
	ID      string   `json:"id"`
	Tags    []string `json:"tags"`
	Color   Color    `json:"color"`
	Weight  float64  `json:"weight"`
	Count   int      `json:"count,omitempty"`
	Secret  string   `json:"-"`
	private string
}

type CreateWidget struct {
	Color Color `json:"color"`
}

type remote struct {
	Name string `json:"name"`
}

func getWidget(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Widget{private: r.PathValue("widgetId")})
}

func createWidget(w http.ResponseWriter, r *http.Request) {
	var in CreateWidget
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Widget{Color: in.Color})
}

const remotePath = "/remotes/"

func fetchRemote(id string) (remote, error) {
	var out remote
	resp, err := http.Get(os.Getenv("REMOTE_URL") + remotePath + id + "?expand=true")
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(body, &out)
	return out, err
}

func ping() error {
	resp, err := http.Get("http://status.example.com/ping")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /widgets/{widgetId}", getWidget)
	mux.HandleFunc("POST /widgets", createWidget)
	_, _ = fetchRemote("1")
	_ = ping()
	_ = http.ListenAndServe(":8080", mux)
}
