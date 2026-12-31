package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPolicyArn = "arn:aws:iam::123456789012:policy/NodePolicy"

// getPolicyVersionOf runs GetPolicyVersion against an IAM server that holds one
// policy with the given document.
func getPolicyVersionOf(t *testing.T, document string) (*ListPolicyVersion, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "text/xml")
		switch r.Form.Get("Action") {
		case "ListPolicies":
			fmt.Fprintf(w, `<ListPoliciesResponse><ListPoliciesResult><Policies><member><Arn>%s</Arn><DefaultVersionId>v1</DefaultVersionId></member></Policies><IsTruncated>false</IsTruncated></ListPoliciesResult></ListPoliciesResponse>`, testPolicyArn)
		case "GetPolicyVersion":
			fmt.Fprintf(w, `<GetPolicyVersionResponse><GetPolicyVersionResult><PolicyVersion><Document>%s</Document><VersionId>v1</VersionId></PolicyVersion></GetPolicyVersionResult></GetPolicyVersionResponse>`, url.QueryEscape(document))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	t.Setenv("AWS_ENDPOINT_URL", server.URL)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")

	return NewEKSSupport().GetPolicyVersion("us-east-1")
}

// IAM accepts one statement without a list around it, and one action or resource
// as a plain string or as a list.
func TestGetPolicyVersion_DocumentForms(t *testing.T) {
	allowAll := []Statement{{Effect: "Allow", Action: []string{"*"}, Resource: "*"}}

	tests := []struct {
		name     string
		document string
		want     []Statement
	}{
		{
			name:     "lists",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["*"],"Resource":"*"}]}`,
			want:     allowAll,
		},
		{
			name:     "single statement",
			document: `{"Version":"2012-10-17","Statement":{"Effect":"Allow","Action":["*"],"Resource":"*"}}`,
			want:     allowAll,
		},
		{
			name:     "single action",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"*","Resource":"*"}]}`,
			want:     allowAll,
		},
		{
			name:     "list with one resource",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["*"],"Resource":["*"]}]}`,
			want:     allowAll,
		},
		{
			name:     "single statement and action, list with one resource",
			document: `{"Version":"2012-10-17","Statement":{"Effect":"Allow","Action":"*","Resource":["*"]}}`,
			want:     allowAll,
		},
		{
			name:     "list of resources with a wildcard",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["*"],"Resource":["arn:aws:s3:::a","*"]}]}`,
			want:     allowAll,
		},
		{
			name:     "list of resources",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:GetObject"],"Resource":["arn:aws:s3:::a","arn:aws:s3:::b"]}]}`,
			want:     []Statement{{Effect: "Allow", Action: []string{"s3:GetObject"}}},
		},
		{
			name:     "statement without action and resource",
			document: `{"Version":"2012-10-17","Statement":[{"Effect":"Deny","NotAction":"iam:*","NotResource":"*"}]}`,
			want:     []Statement{{Effect: "Deny"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := getPolicyVersionOf(t, tt.document)
			require.NoError(t, err)
			require.Contains(t, out.PolicyVersion, testPolicyArn)

			document := out.PolicyVersion[testPolicyArn]
			assert.Equal(t, "2012-10-17", document.Version)
			assert.Equal(t, tt.want, document.Statement)
		})
	}
}

func TestGetPolicyVersion_InvalidDocument(t *testing.T) {
	for _, document := range []string{
		`{"Version":"2012-10-17","Statement":`,
		`{"Version":"2012-10-17","Statement":"Allow"}`,
		`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":7,"Resource":"*"}]}`,
	} {
		t.Run(document, func(t *testing.T) {
			_, err := getPolicyVersionOf(t, document)
			require.ErrorContains(t, err, testPolicyArn)
		})
	}
}

// The policy rules read the statements and the actions as lists and the resource
// as a string.
func TestPolicyVersionDocument_MarshalKeepsLists(t *testing.T) {
	var document PolicyVersionDocument
	require.NoError(t, json.Unmarshal([]byte(`{"Version":"2012-10-17","Statement":{"Effect":"Allow","Action":"ecr:*","Resource":["*"]}}`), &document))

	out, err := json.Marshal(document)
	require.NoError(t, err)
	assert.JSONEq(t, `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["ecr:*"],"Resource":"*"}]}`, string(out))
}
