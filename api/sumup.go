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
	maxSumUpResponseBytes = 64 * 1024
)

type sumUpProvider struct {
	apiKey       string
	merchantCode string
	client       *http.Client
	endpoint     string
}

type sumUpCreateCheckoutRequest struct {
	CheckoutReference string  `json:"checkout_reference"`
	Amount            float64 `json:"amount"`
	Currency          string  `json:"currency"`
	MerchantCode      string  `json:"merchant_code"`
	Description       string  `json:"description"`
	RedirectURL       string  `json:"redirect_url,omitempty"`
	ValidUntil        string  `json:"valid_until,omitempty"`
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

func (p *sumUpProvider) CreatePaymentLink(ctx context.Context, request paymentLinkRequest) (string, error) {
	if p.apiKey == "" || p.merchantCode == "" {
		return "", errors.New("SumUp is not configured")
	}
	if request.AmountCents < 1 || request.Currency != "EUR" {
		return "", errors.New("invalid SumUp checkout amount or currency")
	}

	reference, err := newCheckoutReference()
	if err != nil {
		return "", fmt.Errorf("generate checkout reference: %w", err)
	}

	payload := sumUpCreateCheckoutRequest{
		CheckoutReference: reference,
		Amount:            float64(request.AmountCents) / 100,
		Currency:          request.Currency,
		MerchantCode:      p.merchantCode,
		Description:       request.Description,
		RedirectURL:       request.RedirectURL,
	}
	payload.HostedCheckout.Enabled = true
	if !request.ValidUntil.IsZero() {
		payload.ValidUntil = request.ValidUntil.UTC().Format(time.RFC3339)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode SumUp checkout: %w", err)
	}

	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = sumUpCheckoutEndpoint
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create SumUp request: %w", err)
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
		return "", fmt.Errorf("send SumUp request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("SumUp API returned HTTP %d", response.StatusCode)
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxSumUpResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("read SumUp response: %w", err)
	}
	if len(responseBody) > maxSumUpResponseBytes {
		return "", errors.New("SumUp response exceeded the size limit")
	}

	var result struct {
		HostedCheckoutURL string `json:"hosted_checkout_url"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return "", fmt.Errorf("decode SumUp response: %w", err)
	}
	paymentURL, err := url.Parse(result.HostedCheckoutURL)
	if err != nil ||
		paymentURL.Scheme != "https" ||
		!strings.EqualFold(paymentURL.Hostname(), "checkout.sumup.com") ||
		paymentURL.Port() != "" ||
		paymentURL.User != nil {
		return "", errors.New("SumUp returned an invalid hosted checkout URL")
	}

	return paymentURL.String(), nil
}

func newCheckoutReference() (string, error) {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", err
	}
	return "bde-" + hex.EncodeToString(randomBytes[:]), nil
}
