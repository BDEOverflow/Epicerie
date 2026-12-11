package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	sumUpCheckoutEndpoint = "https://api.sumup.com/v0.1/checkouts"
	sumUpRefundEndpoint   = "https://api.sumup.com/v1.0/merchants/"
	maxSumUpResponseBytes = 64 * 1024
)

type sumUpProvider struct {
	apiKey         string
	merchantCode   string
	client         *http.Client
	endpoint       string
	refundEndpoint string
}

type sumUpCreateCheckoutRequest struct {
	CheckoutReference string  `json:"checkout_reference"`
	Amount            float64 `json:"amount"`
	Currency          string  `json:"currency"`
	MerchantCode      string  `json:"merchant_code"`
	Description       string  `json:"description"`
	RedirectURL       string  `json:"redirect_url,omitempty"`
	ValidUntil        string  `json:"valid_until,omitempty"`
	ReturnURL         string  `json:"return_url,omitempty"`
	HostedCheckout    struct {
		Enabled bool `json:"enabled"`
	} `json:"hosted_checkout"`
}

func newSumUpProviderFromEnv() (paymentLinkProvider, error) {
	apiKey := strings.TrimSpace(os.Getenv("SUMUP_API_KEY"))
	merchantCode := strings.TrimSpace(os.Getenv("SUMUP_MERCHANT_CODE"))
	if apiKey == "" && merchantCode == "" {
		return nil, nil
	}
	if apiKey == "" || merchantCode == "" {
		return nil, errors.New("SUMUP_API_KEY and SUMUP_MERCHANT_CODE must both be configured")
	}

	return &sumUpProvider{
		apiKey:       apiKey,
		merchantCode: merchantCode,
		client:       &http.Client{Timeout: 10 * time.Second},
		endpoint:     sumUpCheckoutEndpoint,
	}, nil
}

func (p *sumUpProvider) CreatePaymentLink(ctx context.Context, request paymentLinkRequest) (paymentLink, error) {
	if p.apiKey == "" || p.merchantCode == "" {
		return paymentLink{}, errors.New("SumUp is not configured")
	}
	if request.AmountCents < 1 || request.Currency != "EUR" {
		return paymentLink{}, errors.New("invalid SumUp checkout amount or currency")
	}

	reference, err := newCheckoutReference()
	if err != nil {
		return paymentLink{}, fmt.Errorf("generate checkout reference: %w", err)
	}

	payload := sumUpCreateCheckoutRequest{
		CheckoutReference: reference,
		Amount:            float64(request.AmountCents) / 100,
		Currency:          request.Currency,
		MerchantCode:      p.merchantCode,
		Description:       request.Description,
		RedirectURL:       request.RedirectURL,
		ReturnURL:         request.WebhookURL,
	}
	payload.HostedCheckout.Enabled = true
	if !request.ValidUntil.IsZero() {
		payload.ValidUntil = request.ValidUntil.UTC().Format(time.RFC3339)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return paymentLink{}, fmt.Errorf("encode SumUp checkout: %w", err)
	}

	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = sumUpCheckoutEndpoint
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return paymentLink{}, fmt.Errorf("create SumUp request: %w", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")

	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return paymentLink{}, fmt.Errorf("send SumUp request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		return paymentLink{}, fmt.Errorf("SumUp API returned HTTP %d", response.StatusCode)
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxSumUpResponseBytes+1))
	if err != nil {
		return paymentLink{}, fmt.Errorf("read SumUp response: %w", err)
	}
	if len(responseBody) > maxSumUpResponseBytes {
		return paymentLink{}, errors.New("SumUp response exceeded the size limit")
	}

	var result struct {
		ID                string `json:"id"`
		HostedCheckoutURL string `json:"hosted_checkout_url"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return paymentLink{}, fmt.Errorf("decode SumUp response: %w", err)
	}
	paymentURL, err := url.Parse(result.HostedCheckoutURL)
	if err != nil ||
		result.ID == "" ||
		paymentURL.Scheme != "https" ||
		!strings.EqualFold(paymentURL.Hostname(), "checkout.sumup.com") ||
		paymentURL.Port() != "" ||
		paymentURL.User != nil {
		return paymentLink{}, errors.New("SumUp returned an invalid hosted checkout URL")
	}

	return paymentLink{ID: result.ID, URL: paymentURL.String()}, nil
}

func (p *sumUpProvider) IsPaid(ctx context.Context, checkoutID string) (bool, error) {
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = sumUpCheckoutEndpoint
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/"+url.PathEscape(checkoutID), nil)
	if err != nil {
		return false, fmt.Errorf("create SumUp request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.apiKey)
	request.Header.Set("Accept", "application/json")

	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return false, fmt.Errorf("send SumUp request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("SumUp API returned HTTP %d", response.StatusCode)
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxSumUpResponseBytes)).Decode(&result); err != nil {
		return false, fmt.Errorf("decode SumUp response: %w", err)
	}
	return result.Status == "PAID", nil
}

// RefundPayment gives back the full amount the buyer paid on this checkout.
func (p *sumUpProvider) RefundPayment(ctx context.Context, checkoutID string) error {
	transactionID, err := p.paidTransaction(ctx, checkoutID)
	if err != nil {
		return err
	}
	endpoint := p.refundEndpoint
	if endpoint == "" {
		endpoint = sumUpRefundEndpoint
	}
	endpoint += url.PathEscape(p.merchantCode) + "/payments/" + url.PathEscape(transactionID) + "/refunds"
	// an empty object refunds the whole transaction
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader("{}"))
	if err != nil {
		return fmt.Errorf("create SumUp refund request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("send SumUp refund: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		// the status alone does not say why SumUp refused
		reason, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("SumUp refund API returned HTTP %d: %q", response.StatusCode, reason)
	}
	return nil
}

// paidTransaction finds the successful payment transaction of a checkout, which SumUp refunds by ID
func (p *sumUpProvider) paidTransaction(ctx context.Context, checkoutID string) (string, error) {
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = sumUpCheckoutEndpoint
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/"+url.PathEscape(checkoutID), nil)
	if err != nil {
		return "", fmt.Errorf("create SumUp request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.apiKey)
	request.Header.Set("Accept", "application/json")

	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("send SumUp request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SumUp API returned HTTP %d", response.StatusCode)
	}
	var result struct {
		Transactions []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"transactions"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxSumUpResponseBytes)).Decode(&result); err != nil {
		return "", fmt.Errorf("decode SumUp response: %w", err)
	}
	fallback := ""
	for _, transaction := range result.Transactions {
		if transaction.ID == "" {
			continue
		}
		if transaction.Status == "SUCCESSFUL" {
			return transaction.ID, nil
		}
		if fallback == "" {
			fallback = transaction.ID
		}
	}
	if fallback == "" {
		return "", errors.New("SumUp checkout has no transaction to refund")
	}
	return fallback, nil
}

func newCheckoutReference() (string, error) {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", err
	}
	return "bde-" + hex.EncodeToString(randomBytes[:]), nil
}
