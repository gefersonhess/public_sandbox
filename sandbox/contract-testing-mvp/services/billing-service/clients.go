package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

type order struct {
	ID         string `json:"id"`
	CustomerID string `json:"customerId"`
	Total      string `json:"total"`
}

type user struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func fetchOrder(ctx context.Context, id string) (order, error) {
	var o order
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, os.Getenv("ORDERS_URL")+"/orders/"+id, nil)
	if err != nil {
		return o, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return o, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return o, fmt.Errorf("orders-service: status %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&o)
	return o, err
}

func fetchUser(ctx context.Context, id string) (user, error) {
	var u user
	base := os.Getenv("USERS_URL")
	url := base + "/users/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return u, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return u, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return u, fmt.Errorf("users-service: status %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&u)
	return u, err
}

func notifyAudit(ctx context.Context, auditURL, orderID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, auditURL+"?order="+orderID, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
