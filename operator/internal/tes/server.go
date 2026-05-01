package tes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

var invalidCredentialChars = regexp.MustCompile(`[^a-z0-9-]+`)

const managedByLabel = "edgecore.io/managed-by"

type Server struct {
	Client           client.Client
	SigningKey       []byte
	DefaultNamespace string
	TokenTTL         time.Duration
	Now              func() time.Time
}

type tokenExchangeRequest struct {
	Namespace      string `json:"namespace,omitempty"`
	SubjectToken   string `json:"subject_token"`
	RequestedScope string `json:"requested_scope"`
	OriginAgent    string `json:"origin_agent"`
	DelegateAgent  string `json:"delegate_agent"`
}

type tokenExchangeResponse struct {
	AccessToken    string   `json:"access_token"`
	TokenType      string   `json:"token_type"`
	ExpiresIn      int      `json:"expires_in"`
	GrantedScopes  []string `json:"granted_scopes"`
	DelegationName string   `json:"delegation_name"`
	TaskScopeName  string   `json:"task_scope_name"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/token-exchange", s.handleTokenExchange)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTokenExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req tokenExchangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if strings.TrimSpace(req.SubjectToken) == "" || strings.TrimSpace(req.RequestedScope) == "" || strings.TrimSpace(req.OriginAgent) == "" || strings.TrimSpace(req.DelegateAgent) == "" {
		writeError(w, http.StatusBadRequest, "subject_token, requested_scope, origin_agent, and delegate_agent are required")
		return
	}

	subjectClaims, err := s.parseToken(req.SubjectToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_subject_token")
		return
	}

	granted := intersectScopes(scopeList(subjectClaims.Scope), scopeList(req.RequestedScope))
	if len(granted) == 0 {
		writeError(w, http.StatusForbidden, "insufficient_scope")
		return
	}

	expiresAt := s.now().Add(s.tokenTTL())
	accessToken, tokenID, err := s.mintToken(subjectClaims.Subject, granted, req.OriginAgent, req.DelegateAgent, expiresAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token_mint_failed")
		return
	}

	name := delegatedCredentialName(req.OriginAgent, req.DelegateAgent, s.now())
	credential := &edgev1.DelegatedCredential{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: s.namespace(req.Namespace),
			Labels: map[string]string{
				managedByLabel:             "edgecore-token-exchange-service",
				"edgecore.io/origin-agent": req.OriginAgent,
				"edgecore.io/delegate":     req.DelegateAgent,
			},
		},
		Spec: edgev1.DelegatedCredentialSpec{
			OriginAgent:   req.OriginAgent,
			DelegateAgent: req.DelegateAgent,
			GrantedScopes: granted,
			Subject:       subjectClaims.Subject,
			ExpiresAt:     metav1.NewTime(expiresAt),
		},
		Status: edgev1.DelegatedCredentialStatus{
			Phase:    edgev1.DelegatedCredentialPhaseActive,
			IssuedAt: ptrTime(s.now()),
			TokenID:  tokenID,
		},
	}
	if err := s.Client.Create(r.Context(), credential); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	scopeName := taskScopeName(name)
	taskScope := &edgev1.TaskScope{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopeName,
			Namespace: s.namespace(req.Namespace),
			Labels: map[string]string{
				managedByLabel:             "edgecore-token-exchange-service",
				"edgecore.io/origin-agent": req.OriginAgent,
				"edgecore.io/delegate":     req.DelegateAgent,
			},
		},
		Spec: edgev1.TaskScopeSpec{
			DelegationRef:   corev1.LocalObjectReference{Name: name},
			RequestingAgent: req.OriginAgent,
			OnBehalfOf: edgev1.TaskSubject{
				UserID:            subjectClaims.Subject,
				SessionID:         tokenID,
				OriginalRequestID: tokenID,
			},
			Tools: []edgev1.TaskScopeTool{{
				ToolID:     req.DelegateAgent,
				Operations: granted,
				AllowedQueries: []edgev1.TaskScopeAllowedQuery{{
					Pattern: "*",
				}},
			}},
			IssuedAt:      metav1.NewTime(s.now()),
			ExpiresAt:     metav1.NewTime(expiresAt),
			TransactionID: tokenID,
		},
		Status: edgev1.TaskScopeStatus{
			Phase:         edgev1.TaskScopePhaseActive,
			TokenIssuedAt: ptrTime(s.now()),
		},
	}
	if err := s.Client.Create(r.Context(), taskScope); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, tokenExchangeResponse{
		AccessToken:    accessToken,
		TokenType:      "Bearer",
		ExpiresIn:      int(s.tokenTTL().Seconds()),
		GrantedScopes:  granted,
		DelegationName: name,
		TaskScopeName:  scopeName,
	})
}

type subjectClaims struct {
	Subject string
	Scope   string
}

func (s *Server) parseToken(raw string) (subjectClaims, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.SigningKey, nil
	})
	if err != nil {
		return subjectClaims{}, err
	}
	subject, _ := claims["sub"].(string)
	scope, _ := claims["scope"].(string)
	if subject == "" {
		return subjectClaims{}, fmt.Errorf("missing sub")
	}
	return subjectClaims{Subject: subject, Scope: scope}, nil
}

func (s *Server) mintToken(subject string, scopes []string, originAgent, delegateAgent string, expiresAt time.Time) (string, string, error) {
	tokenID := delegatedCredentialName(originAgent, delegateAgent, s.now())
	claims := jwt.MapClaims{
		"sub":   subject,
		"scope": strings.Join(scopes, " "),
		"azp":   originAgent,
		"act":   delegateAgent,
		"iat":   s.now().Unix(),
		"exp":   expiresAt.Unix(),
		"jti":   tokenID,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.SigningKey)
	return signed, tokenID, err
}

func intersectScopes(granted, requested []string) []string {
	set := map[string]struct{}{}
	for _, item := range granted {
		set[item] = struct{}{}
	}
	result := make([]string, 0, len(requested))
	for _, item := range requested {
		if _, ok := set[item]; !ok {
			continue
		}
		if !slices.Contains(result, item) {
			result = append(result, item)
		}
	}
	return result
}

func scopeList(raw string) []string {
	items := strings.Fields(strings.TrimSpace(raw))
	if len(items) == 0 {
		return nil
	}
	return items
}

func delegatedCredentialName(originAgent, delegateAgent string, now time.Time) string {
	base := strings.ToLower(originAgent + "-" + delegateAgent + "-" + now.UTC().Format("150405"))
	base = invalidCredentialChars.ReplaceAllString(base, "-")
	if len(base) > 63 {
		base = base[:63]
	}
	return strings.Trim(base, "-")
}

func taskScopeName(delegationName string) string {
	name := delegationName + "-scope"
	if len(name) > 63 {
		name = name[:63]
	}
	return strings.Trim(name, "-")
}

func (s *Server) namespace(raw string) string {
	if strings.TrimSpace(raw) != "" {
		return raw
	}
	if strings.TrimSpace(s.DefaultNamespace) != "" {
		return s.DefaultNamespace
	}
	return "edgecore-system"
}

func (s *Server) tokenTTL() time.Duration {
	if s.TokenTTL <= 0 {
		return 15 * time.Minute
	}
	return s.TokenTTL
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func ptrTime(t time.Time) *metav1.Time {
	value := metav1.NewTime(t.UTC())
	return &value
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, errorResponse{Error: message})
}

func NewScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = edgev1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	return scheme
}
