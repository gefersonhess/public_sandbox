package main

import (
	"encoding/json"
	"log"
	"net/http"
)

type Tier string

const (
	TierBasic   Tier = "BASIC"
	TierPremium Tier = "PREMIUM"
)

type User struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Email string  `json:"email"`
	Phone *string `json:"phone,omitempty"`
	Tier  Tier    `json:"tier"`
}

func getUser(w http.ResponseWriter, r *http.Request) {
	user := User{ID: r.PathValue("id"), Name: "Ada", Email: "ada@example.com", Tier: TierBasic}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(user); err != nil {
		log.Printf("encode user: %v", err)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/{id}", getUser)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
