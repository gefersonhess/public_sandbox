package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

type Invoice struct {
	OrderID      string `json:"orderId"`
	CustomerName string `json:"customerName"`
	Amount       string `json:"amount"`
	IssuedAt     string `json:"issuedAt"`
}

type server struct {
	auditURL string
}

func (s *server) getInvoice(w http.ResponseWriter, r *http.Request) {
	o, err := fetchOrder(r.Context(), r.PathValue("orderId"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	u, err := fetchUser(r.Context(), o.CustomerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if err := notifyAudit(r.Context(), s.auditURL, o.ID); err != nil {
		log.Printf("audit: %v", err)
	}
	invoice := Invoice{OrderID: o.ID, CustomerName: u.Name, Amount: o.Total, IssuedAt: time.Now().UTC().Format(time.RFC3339)}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(invoice); err != nil {
		log.Printf("encode invoice: %v", err)
	}
}

func main() {
	s := &server{auditURL: os.Getenv("AUDIT_URL")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /invoices/{orderId}", s.getInvoice)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
