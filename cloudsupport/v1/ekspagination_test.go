package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func useAWSServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("AWS_ENDPOINT_URL", server.URL)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_MAX_ATTEMPTS", "1")
}

func TestGetDescribeRepositories_Pages(t *testing.T) {
	const pages = 3
	serve := func(failedPage int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var input struct{ NextToken string }
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Errorf("request body: %v", err)
			}
			page := 1
			if input.NextToken != "" {
				fmt.Sscanf(input.NextToken, "page-%d", &page)
			}
			w.Header().Set("Content-Type", "application/x-amz-json-1.1")
			if page == failedPage {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"__type":"InvalidParameterException"}`))
				return
			}
			next := ""
			if page < pages {
				next = fmt.Sprintf(`,"nextToken":"page-%d"`, page+1)
			}
			fmt.Fprintf(w, `{"repositories":[{"repositoryName":"repo-%d","imageScanningConfiguration":{"scanOnPush":false}}]%s}`, page, next)
		}
	}

	t.Run("all pages", func(t *testing.T) {
		useAWSServer(t, serve(0))
		out, err := NewEKSSupport().GetDescribeRepositories("us-east-1")
		require.NoError(t, err)
		var names []string
		for _, repository := range out.Repositories {
			names = append(names, *repository.RepositoryName)
		}
		assert.Equal(t, []string{"repo-1", "repo-2", "repo-3"}, names)
		assert.Nil(t, out.NextToken)
	})

	t.Run("a page fails", func(t *testing.T) {
		useAWSServer(t, serve(2))
		out, err := NewEKSSupport().GetDescribeRepositories("us-east-1")
		require.Error(t, err, "a partial list must not look complete")
		assert.Nil(t, out)
	})
}

func TestGetListEntitiesForPolicies_Pages(t *testing.T) {
	const policyArn = "arn:aws:iam::123456789012:policy/PolicyA"
	serve := func(secondPage http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			r.ParseForm()
			w.Header().Set("Content-Type", "text/xml")
			switch {
			case r.Form.Get("Action") == "ListPolicies":
				fmt.Fprintf(w, `<ListPoliciesResponse><ListPoliciesResult><Policies><member><Arn>%s</Arn></member></Policies><IsTruncated>false</IsTruncated></ListPoliciesResult></ListPoliciesResponse>`, policyArn)
			case r.Form.Get("Marker") == "":
				w.Write([]byte(`<ListEntitiesForPolicyResponse><ListEntitiesForPolicyResult>
  <PolicyGroups><member><GroupName>group-1</GroupName></member></PolicyGroups>
  <PolicyUsers><member><UserName>user-1</UserName></member></PolicyUsers>
  <PolicyRoles><member><RoleName>role-1</RoleName></member></PolicyRoles>
  <IsTruncated>true</IsTruncated><Marker>page-2</Marker>
</ListEntitiesForPolicyResult></ListEntitiesForPolicyResponse>`))
			default:
				secondPage(w, r)
			}
		}
	}

	t.Run("all pages", func(t *testing.T) {
		useAWSServer(t, serve(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`<ListEntitiesForPolicyResponse><ListEntitiesForPolicyResult>
  <PolicyGroups><member><GroupName>group-2</GroupName></member></PolicyGroups>
  <PolicyUsers><member><UserName>user-2</UserName></member></PolicyUsers>
  <PolicyRoles><member><RoleName>NodeInstanceRole</RoleName></member></PolicyRoles>
  <IsTruncated>false</IsTruncated>
</ListEntitiesForPolicyResult></ListEntitiesForPolicyResponse>`))
		}))
		out, err := NewEKSSupport().GetListEntitiesForPolicies("us-east-1")
		require.NoError(t, err)
		entities := out.EntitiesForPolicies[policyArn]
		require.NotNil(t, entities)
		require.Len(t, entities.PolicyGroups, 2)
		assert.Equal(t, "group-2", *entities.PolicyGroups[1].GroupName)
		require.Len(t, entities.PolicyUsers, 2)
		assert.Equal(t, "user-2", *entities.PolicyUsers[1].UserName)
		require.Len(t, entities.PolicyRoles, 2)
		assert.Equal(t, "NodeInstanceRole", *entities.PolicyRoles[1].RoleName)
		assert.False(t, entities.IsTruncated)
		assert.Nil(t, entities.Marker)
	})

	t.Run("a page fails", func(t *testing.T) {
		useAWSServer(t, serve(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`))
		}))
		out, err := NewEKSSupport().GetListEntitiesForPolicies("us-east-1")
		require.Error(t, err, "a partial list must not look complete")
		assert.Nil(t, out)
	})

	t.Run("the inventory deadline covers later pages", func(t *testing.T) {
		useAWSServer(t, serve(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		t.Setenv(KS_EKS_INVENTORY_TIMEOUT_ENV_VAR, "300ms")
		_, err := NewEKSSupport().GetListEntitiesForPolicies("us-east-1")
		require.ErrorContains(t, err, "deadline exceeded")
	})
}
