package gameapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"uuid"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	defaultHTTPAddress = "http://localhost:8080"
	defaultGRPCAddress = "localhost:8081"

	createSessionPath = "/v1/sessions"
)

func httpBaseURL() string {
	if address := os.Getenv("GAME_API_HTTP"); address != "" {
		return address
	}

	return defaultHTTPAddress
}

func grpcAddress() string {
	if address := os.Getenv("GAME_API_GRPC"); address != "" {
		return address
	}

	return defaultGRPCAddress
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
	}
}

func newGRPCClient(t *testing.T) sessionv1.SessionServiceClient {
	t.Helper()

	conn, err := grpc.NewClient(
		grpcAddress(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("Failed to create gRPC connection: %v", err)
	}

	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Logf("Failed to close gRPC connection: %v", err)
		}
	})

	return sessionv1.NewSessionServiceClient(conn)
}

func newTestContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	t.Cleanup(cancel)

	return ctx
}

func newPlayerID() string {
	return uuid.New().String()
}

// -----------------------------------------------------------------------------
// gRPC integration tests
// -----------------------------------------------------------------------------

func TestGameAPIGRPCCreateSession(t *testing.T) {
	client := newGRPCClient(t)
	ctx := newTestContext(t)

	resp, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{
		PlayerId: newPlayerID(),
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	gameSession := resp.GetSession()

	if gameSession == nil {
		t.Fatal("Expected session, got nil")
	}

	if gameSession.GetId() == "" {
		t.Fatal("Expected session ID, got empty string")
	}

	if gameSession.GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_QUEUED {
		t.Errorf("Unexpected status: %v", gameSession.GetStatus())
	}

	t.Logf("gRPC session created: %s", gameSession.GetId())
}

func TestGameAPIGRPCCreateGetAndCancelSession(t *testing.T) {
	client := newGRPCClient(t)
	ctx := newTestContext(t)

	// 1. Create session.
	createResp, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{
		PlayerId: newPlayerID(),
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	sessionID := createResp.GetSession().GetId()

	if sessionID == "" {
		t.Fatal("CreateSession returned empty session ID")
	}

	t.Logf("Created session: %s", sessionID)

	// 2. Get session.
	getResp, err := client.GetSession(ctx, &sessionv1.GetSessionRequest{
		SessionId: sessionID,
	})
	if err != nil {
		t.Fatalf("GetSession failed: %v", err)
	}

	if getResp.GetSession().GetId() != sessionID {
		t.Fatalf(
			"Unexpected session ID: got %s, want %s",
			getResp.GetSession().GetId(),
			sessionID,
		)
	}

	t.Logf("Retrieved session: %s", sessionID)

	// 3. Cancel session.
	cancelResp, err := client.CancelSession(ctx, &sessionv1.CancelSessionRequest{
		SessionId: sessionID,
	})
	if err != nil {
		t.Fatalf("CancelSession failed: %v", err)
	}

	if cancelResp.GetSession().GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_CANCELLED {
		t.Fatalf(
			"Unexpected status: got %v, want CANCELLED",
			cancelResp.GetSession().GetStatus(),
		)
	}

	t.Logf("Cancelled session: %s", sessionID)
}

func TestGameAPIGRPCInvalidPlayerID(t *testing.T) {
	client := newGRPCClient(t)
	ctx := newTestContext(t)

	_, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{
		PlayerId: "invalid-uuid",
	})

	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf(
			"Unexpected gRPC code: got %v, want %v",
			status.Code(err),
			codes.InvalidArgument,
		)
	}

	t.Log("Invalid player ID correctly rejected")
}

func TestGameAPIGRPCSessionNotFound(t *testing.T) {
	client := newGRPCClient(t)
	ctx := newTestContext(t)

	_, err := client.GetSession(ctx, &sessionv1.GetSessionRequest{
		SessionId: uuid.New().String(),
	})

	if status.Code(err) != codes.NotFound {
		t.Fatalf(
			"Unexpected gRPC code: got %v, want %v",
			status.Code(err),
			codes.NotFound,
		)
	}

	t.Log("Unknown session correctly returned NotFound")
}

// -----------------------------------------------------------------------------
// REST integration tests
// -----------------------------------------------------------------------------

func restRequest(
	t *testing.T,
	method string,
	path string,
	request any,
	response any,
	expectedStatus int,
) {
	t.Helper()

	var body io.Reader

	if request != nil {
		payload, err := protojson.Marshal(request.(interface {
			ProtoReflect() protoreflect.Message
		}))
		if err != nil {
			t.Fatalf("Failed to marshal request: %v", err)
		}

		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequest(
		method,
		httpBaseURL()+path,
		body,
	)
	if err != nil {
		t.Fatalf("Failed to create HTTP request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := newHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("REST request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != expectedStatus {
		responseBody, _ := io.ReadAll(resp.Body)

		t.Fatalf(
			"Unexpected HTTP status: got %d, want %d, body: %s",
			resp.StatusCode,
			expectedStatus,
			string(responseBody),
		)
	}

	if response != nil {
		payload, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("Failed to read response: %v", err)
		}

		message, ok := response.(proto.Message)
		if !ok {
			t.Fatal("Response must implement proto.Message")
		}

		if err := protojson.Unmarshal(payload, message); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
	}
}

func TestGameAPIRESTCreateSession(t *testing.T) {
	var resp sessionv1.CreateSessionResponse

	restRequest(
		t,
		http.MethodPost,
		createSessionPath,
		&sessionv1.CreateSessionRequest{
			PlayerId: newPlayerID(),
		},
		&resp,
		http.StatusOK,
	)

	gameSession := resp.GetSession()

	if gameSession == nil {
		t.Fatal("Expected session, got nil")
	}

	if gameSession.GetId() == "" {
		t.Fatal("Expected session ID, got empty string")
	}

	if gameSession.GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_QUEUED {
		t.Errorf("Unexpected status: %v", gameSession.GetStatus())
	}

	t.Logf("REST session created: %s", gameSession.GetId())
}

func TestGameAPIRESTCreateGetAndCancelSession(t *testing.T) {
	// 1. Create session.
	var createResp sessionv1.CreateSessionResponse

	restRequest(
		t,
		http.MethodPost,
		createSessionPath,
		&sessionv1.CreateSessionRequest{
			PlayerId: newPlayerID(),
		},
		&createResp,
		http.StatusOK,
	)

	sessionID := createResp.GetSession().GetId()

	if sessionID == "" {
		t.Fatal("CreateSession returned empty session ID")
	}

	t.Logf("Created session: %s", sessionID)

	// 2. Get session.
	var getResp sessionv1.GetSessionResponse

	restRequest(
		t,
		http.MethodGet,
		fmt.Sprintf("%s/%s", createSessionPath, sessionID),
		nil,
		&getResp,
		http.StatusOK,
	)

	if getResp.GetSession().GetId() != sessionID {
		t.Fatalf(
			"Unexpected session ID: got %s, want %s",
			getResp.GetSession().GetId(),
			sessionID,
		)
	}

	t.Logf("Retrieved session: %s", sessionID)

	// 3. Cancel session.
	var cancelResp sessionv1.CancelSessionResponse

	restRequest(
		t,
		http.MethodDelete,
		fmt.Sprintf("%s/%s", createSessionPath, sessionID),
		nil,
		&cancelResp,
		http.StatusOK,
	)

	if cancelResp.GetSession().GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_CANCELLED {
		t.Fatalf(
			"Unexpected status: got %v, want CANCELLED",
			cancelResp.GetSession().GetStatus(),
		)
	}

	t.Logf("Cancelled session: %s", sessionID)
}

func TestGameAPIRESTInvalidPlayerID(t *testing.T) {
	restRequest(
		t,
		http.MethodPost,
		createSessionPath,
		&sessionv1.CreateSessionRequest{
			PlayerId: "invalid-uuid",
		},
		nil,
		http.StatusBadRequest,
	)

	t.Log("Invalid player ID correctly rejected")
}

func TestGameAPIRESTSessionNotFound(t *testing.T) {
	restRequest(
		t,
		http.MethodGet,
		fmt.Sprintf("%s/%s", createSessionPath, uuid.New().String()),
		nil,
		nil,
		http.StatusNotFound,
	)

	t.Log("Unknown session correctly returned 404")
}
