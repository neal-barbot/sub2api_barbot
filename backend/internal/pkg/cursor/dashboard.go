package cursor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DashboardClient queries Cursor usage/quota via Connect RPC JSON endpoints.
type DashboardClient struct {
	httpClient *http.Client
}

func NewDashboardClient() *DashboardClient {
	return &DashboardClient{httpClient: &http.Client{Timeout: 30 * time.Second}}
}

type PlanUsageResponse struct {
	PlanUsage struct {
		TotalPercentUsed float64 `json:"totalPercentUsed"`
		Limit            int64   `json:"limit"`
		Remaining        int64   `json:"remaining"`
	} `json:"planUsage"`
}

type PlanInfoResponse struct {
	PlanInfo struct {
		PlanName            string `json:"planName"`
		IncludedAmountCents int64  `json:"includedAmountCents"`
		Price               string `json:"price"`
	} `json:"planInfo"`
}

func (c *DashboardClient) GetCurrentPeriodUsage(ctx context.Context, accessToken string) (*PlanUsageResponse, error) {
	var out PlanUsageResponse
	if err := c.postDashboard(ctx, accessToken, "/aiserver.v1.DashboardService/GetCurrentPeriodUsage", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *DashboardClient) GetPlanInfo(ctx context.Context, accessToken string) (*PlanInfoResponse, error) {
	var out PlanInfoResponse
	if err := c.postDashboard(ctx, accessToken, "/aiserver.v1.DashboardService/GetPlanInfo", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *DashboardClient) postDashboard(ctx context.Context, accessToken, path string, out any) error {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return fmt.Errorf("access_token is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, APIBaseURL+path, bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("cursor dashboard request failed: status=%d body=%s", resp.StatusCode, string(body))
	}
	return json.Unmarshal(body, out)
}
