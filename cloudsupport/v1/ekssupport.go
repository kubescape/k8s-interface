package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	//"github.com/aws/aws-sdk-go-v2/aws/session"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/kubescape/go-logger"
	"github.com/kubescape/go-logger/helpers"
	"github.com/kubescape/k8s-interface/k8sinterface"
)

type IEKSSupport interface {
	GetClusterDescribe(currContext string, region string) (*eks.DescribeClusterOutput, error)
	GetName(*eks.DescribeClusterOutput) string
	GetRegion(cluster string) (string, error)
	GetContextName(cluster string) string
	GetDescribeRepositories(region string) (*ecr.DescribeRepositoriesOutput, error)
	GetListEntitiesForPolicies(region string) (*ListEntitiesForPolicies, error)
	GetPolicyVersion(region string) (*ListPolicyVersion, error)
}

type EKSSupport struct {
}

var (
	// KS_EKS_INVENTORY_TIMEOUT_ENV_VAR sets an optional overall deadline for
	// the IAM inventory (all ListPolicies pages plus one call per policy), as a
	// Go duration such as "2m". Unset or empty means no overall deadline, so a
	// large but healthy inventory is not cut off; each request is still bounded
	// by eksCallTimeout. A value that does not parse or is not positive (for
	// example "30" with no unit) is logged as a warning and ignored.
	KS_EKS_INVENTORY_TIMEOUT_ENV_VAR = "KS_EKS_INVENTORY_TIMEOUT"
)

const (
	awsauthconfigmap = "aws-auth"

	// Bounds AWS SDK and IAM/ECR calls so an air-gapped or otherwise
	// unreachable AWS control plane cannot stall the scan loop.
	eksCallTimeout            = 5 * time.Second
	eksRBACEnumerationTimeout = 30 * time.Second
)

type awsAuth struct {
	MapRoles []*mappedRoles `json:"mapRoles"`
	MapUsers []*mappedUsers `json:"mapUsers"`
}

type mappedRoles struct {
	RoleArn  string   `json:"rolearn"`
	Username string   `json:"username"`
	Groups   []string `json:"groups,omitempty"`
}

type mappedUsers struct {
	UserArn  string   `json:"userarn"`
	Username string   `json:"username"`
	Groups   []string `json:"groups,omitempty"`
}

type ListEntitiesForPolicies struct {
	EntitiesForPolicies map[string]*iam.ListEntitiesForPolicyOutput `json:"rolesPolicies"`
}

type PolicyVersionDocument struct {
	Version   string      `json:"Version"`
	Statement []Statement `json:"Statement"`
}

type Statement struct {
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource string   `json:"Resource"`
}

type ListPolicyVersion struct {
	PolicyVersion map[string]*PolicyVersionDocument `json:"policiesDocuments"`
}

func NewEKSSupport() *EKSSupport {
	return &EKSSupport{}
}

func (eksSupport *EKSSupport) GetClusterDescribe(cluster string, region string) (*eks.DescribeClusterOutput, error) {
	ctx, cancel := context.WithTimeout(context.Background(), eksCallTimeout)
	defer cancel()

	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("error: fail to load AWS SDK default %v", err)
	}
	awsConfig.Region = region
	svc := eks.NewFromConfig(awsConfig)
	input := &eks.DescribeClusterInput{
		Name: aws.String(cluster),
	}

	result, err := svc.DescribeCluster(ctx, input)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (eksSupport *EKSSupport) GetName(describe *eks.DescribeClusterOutput) string {
	return *describe.Cluster.Name
}

func (eksSupport *EKSSupport) GetRegion(cluster string) (string, error) {
	region, present := os.LookupEnv(KS_CLOUD_REGION_ENV_VAR)
	if present && region != "" {
		return region, nil
	}

	region, present = os.LookupEnv("AWS_REGION")
	if present && region != "" {
		return region, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), eksCallTimeout)
	defer cancel()

	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err == nil && awsConfig.Region != "" {
		return awsConfig.Region, nil
	}

	if parsed, err := arn.Parse(cluster); err == nil && parsed.Region != "" {
		return parsed.Region, nil
	}

	splittedClusterContext := strings.Split(cluster, "-")
	if len(splittedClusterContext) >= 6 {
		return strings.Join(splittedClusterContext[3:6], "-"), nil
	}

	return "", fmt.Errorf("failed to get region: tried environment variables (KS_CLOUD_REGION, AWS_REGION), AWS config, and cluster name parsing")
}

func (eksSupport *EKSSupport) GetContextName(cluster string) string {
	if cluster != "" {
		splittedCluster := strings.Split(cluster, ".")
		if len(splittedCluster) > 1 {
			return splittedCluster[0]
		}
	}
	splittedCluster := strings.Split(k8sinterface.GetContextName(), ".")
	if len(splittedCluster) > 1 {
		return splittedCluster[0]
	}

	splittedCluster = strings.Split(cluster, ":")
	if len(splittedCluster) > 5 {
		clusterName := splittedCluster[len(splittedCluster)-1]
		clusterNameFiltered := strings.Replace(clusterName, "cluster-", "", 1)
		if clusterName != clusterNameFiltered {
			return clusterNameFiltered
		}
	}

	splittedCluster = strings.Split(k8sinterface.GetContextName(), "/")
	if len(splittedCluster) > 1 {
		return splittedCluster[len(splittedCluster)-1]
	}

	if cluster != "" {
		return cluster
	}

	return ""
}

func (EKSSupport *EKSSupport) GetEKSCfgMap(kapi *k8sinterface.KubernetesApi, namespace string) (*v1.ConfigMap, error) {
	var authData awsAuth

	ctx, cancel := context.WithTimeout(context.Background(), eksCallTimeout)
	defer cancel()

	eksCfgMap, err := kapi.KubernetesClient.CoreV1().ConfigMaps(namespace).Get(ctx, awsauthconfigmap, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	if mapRoles, ok := eksCfgMap.Data["mapRoles"]; ok {
		if err := json.Unmarshal([]byte(mapRoles), &authData.MapRoles); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("'mapRoles' is missing from the EKS config object")
	}

	if mapUsers, ok := eksCfgMap.Data["mapUsers"]; ok {
		if err := json.Unmarshal([]byte(mapUsers), &authData.MapUsers); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("'mapUsers' is missing from the EKS config object")
	}

	return eksCfgMap, nil
}

func (eksSupport *EKSSupport) GetDescribeRepositories(region string) (*ecr.DescribeRepositoriesOutput, error) {
	loadCtx, loadCancel := context.WithTimeout(context.Background(), eksRBACEnumerationTimeout)
	awsConfig, err := config.LoadDefaultConfig(loadCtx)
	loadCancel()
	if err != nil {
		return nil, fmt.Errorf("error: fail to load AWS SDK default %v", err)
	}
	awsConfig.Region = region
	svc := ecr.NewFromConfig(awsConfig)
	paginator := ecr.NewDescribeRepositoriesPaginator(svc, &ecr.DescribeRepositoriesInput{
		MaxResults: aws.Int32(100),
	})

	// The result is the first page with the repositories of all pages. The timeout is
	// per page, so a large registry is not cut off.
	var result *ecr.DescribeRepositoriesOutput
	for paginator.HasMorePages() {
		pageCtx, pageCancel := context.WithTimeout(context.Background(), eksRBACEnumerationTimeout)
		page, err := paginator.NextPage(pageCtx)
		pageCancel()
		if err != nil {
			return nil, err
		}
		if result == nil {
			result = page
			continue
		}
		result.Repositories = append(result.Repositories, page.Repositories...)
	}
	result.NextToken = nil
	return result, nil
}

// inventoryTimeout reads KS_EKS_INVENTORY_TIMEOUT_ENV_VAR. It returns 0 when
// the variable is unset or empty, and an error when it is set to anything
// other than a positive duration.
func inventoryTimeout() (time.Duration, error) {
	val := os.Getenv(KS_EKS_INVENTORY_TIMEOUT_ENV_VAR)
	if val == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("inventory timeout must be positive, got %q", val)
	}
	return d, nil
}

func getInventoryContext() (context.Context, context.CancelFunc) {
	d, err := inventoryTimeout()
	if err != nil {
		logger.L().Warning("ignoring invalid EKS inventory timeout, the IAM inventory runs without an overall deadline",
			helpers.String("environment", KS_EKS_INVENTORY_TIMEOUT_ENV_VAR), helpers.Error(err))
	}
	if d == 0 {
		return context.Background(), func() {}
	}
	return context.WithTimeout(context.Background(), d)
}

func (eksSupport *EKSSupport) GetListEntitiesForPolicies(region string) (*ListEntitiesForPolicies, error) {
	parentCtx, parentCancel := getInventoryContext()
	defer parentCancel()

	loadCtx, loadCancel := context.WithTimeout(parentCtx, eksCallTimeout)
	awsConfig, err := config.LoadDefaultConfig(loadCtx)
	loadCancel()
	if err != nil {
		return nil, fmt.Errorf("error: fail to load AWS SDK default %v", err)
	}
	// Without a region from the caller, the one of the environment stays.
	if region != "" {
		awsConfig.Region = region
	}
	svc := iam.NewFromConfig(awsConfig)
	input := &iam.ListPoliciesInput{}

	result, err := listPoliciesWithPagination(parentCtx, svc, input)
	if err != nil {
		return nil, err
	}
	allEntitiesForPolicies := map[string]*iam.ListEntitiesForPolicyOutput{}
	for _, policy := range result {
		if policy.Arn == nil {
			continue
		}
		inp := &iam.ListEntitiesForPolicyInput{
			PolicyArn: policy.Arn,
		}
		entitiesForPolicy, err := listEntitiesForPolicyWithPagination(parentCtx, svc, inp)
		if err != nil {
			return nil, err
		}
		allEntitiesForPolicies[*policy.Arn] = entitiesForPolicy
	}
	return &ListEntitiesForPolicies{EntitiesForPolicies: allEntitiesForPolicies}, nil
}

// listEntitiesForPolicyWithPagination returns the first page with the groups, users and
// roles of all pages.
func listEntitiesForPolicyWithPagination(parentCtx context.Context, svc *iam.Client, input *iam.ListEntitiesForPolicyInput) (*iam.ListEntitiesForPolicyOutput, error) {
	paginator := iam.NewListEntitiesForPolicyPaginator(svc, input)

	var result *iam.ListEntitiesForPolicyOutput
	for paginator.HasMorePages() {
		pageCtx, pageCancel := context.WithTimeout(parentCtx, eksCallTimeout)
		page, err := paginator.NextPage(pageCtx)
		pageCancel()
		if err != nil {
			return nil, err
		}
		if result == nil {
			result = page
			continue
		}
		result.PolicyGroups = append(result.PolicyGroups, page.PolicyGroups...)
		result.PolicyUsers = append(result.PolicyUsers, page.PolicyUsers...)
		result.PolicyRoles = append(result.PolicyRoles, page.PolicyRoles...)
	}
	result.IsTruncated = false
	result.Marker = nil
	return result, nil
}

func (eksSupport *EKSSupport) GetPolicyVersion(region string) (*ListPolicyVersion, error) {
	parentCtx, parentCancel := getInventoryContext()
	defer parentCancel()

	loadCtx, loadCancel := context.WithTimeout(parentCtx, eksCallTimeout)
	awsConfig, err := config.LoadDefaultConfig(loadCtx)
	loadCancel()
	if err != nil {
		return nil, fmt.Errorf("error: fail to load AWS SDK default %v", err)
	}
	awsConfig.Region = region
	svc := iam.NewFromConfig(awsConfig)

	input := &iam.ListPoliciesInput{}
	result, err := listPoliciesWithPagination(parentCtx, svc, input)
	if err != nil {
		return nil, fmt.Errorf("error: fail to list policies: %v", err)
	}

	policyVersionContents := map[string]*PolicyVersionDocument{}
	for _, policy := range result {
		if policy.DefaultVersionId == nil || policy.Arn == nil {
			continue
		}
		policyVersionInput := &iam.GetPolicyVersionInput{
			PolicyArn: policy.Arn,
			VersionId: policy.DefaultVersionId,
		}
		callCtx, callCancel := context.WithTimeout(parentCtx, eksCallTimeout)
		policyVersionContent, err := svc.GetPolicyVersion(callCtx, policyVersionInput)
		callCancel()
		if err != nil {
			return nil, fmt.Errorf("error: fail to get policy version: %v", err)
		}
		if policyVersionContent.PolicyVersion == nil || policyVersionContent.PolicyVersion.Document == nil {
			continue
		}
		policyVersionDocument, err := url.QueryUnescape(*policyVersionContent.PolicyVersion.Document)
		if err != nil {
			return nil, fmt.Errorf("error: fail to decode Document field: %v", err)
		}
		pDocument := PolicyVersionDocument{}
		if err := json.Unmarshal([]byte(policyVersionDocument), &pDocument); err != nil {
			return nil, fmt.Errorf("error: fail to parse the document of policy %s: %w", *policy.Arn, err)
		}

		policyVersionContents[*policy.Arn] = &pDocument
	}
	return &ListPolicyVersion{PolicyVersion: policyVersionContents}, nil
}

func listPoliciesWithPagination(parentCtx context.Context, svc *iam.Client, input *iam.ListPoliciesInput) ([]types.Policy, error) {
	paginator := iam.NewListPoliciesPaginator(svc, input)

	var policiesList []types.Policy
	for paginator.HasMorePages() {
		pageCtx, pageCancel := context.WithTimeout(parentCtx, eksCallTimeout)
		output, err := paginator.NextPage(pageCtx)
		pageCancel()
		if err != nil {
			return nil, fmt.Errorf("error: fail to list policies: %v", err)
		}
		for _, policy := range output.Policies {
			policiesList = append(policiesList, policy)
		}
	}
	return policiesList, nil
}
