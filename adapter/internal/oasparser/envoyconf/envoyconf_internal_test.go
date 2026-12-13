/*
 * Copyright (c) 2020-2026, Choreo Labs LLC. (https://choreolabs.com).
 *
 * Choreo Labs licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

package envoyconf

import (
	"io/ioutil"
	"log"
	"regexp"
	"strings"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	cors_filter_v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/cors/v3"
	extAuthService "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	envoy_type_matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	metadatav3 "github.com/envoyproxy/go-control-plane/envoy/type/metadata/v3"
	"github.com/envoyproxy/go-control-plane/pkg/wellknown"
	"github.com/golang/protobuf/ptypes"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/stretchr/testify/assert"
	"github.com/wso2/product-microgateway/adapter/config"
	"github.com/wso2/product-microgateway/adapter/internal/oasparser/model"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestGenerateRoutePaths(t *testing.T) {
	// Tested features
	// 1. Route regex when xWso2BasePath is provided
	// 2. Route regex when xWso2BasePath is empty
	xWso2BasePath := "/xWso2BasePath"
	basePath := "/basePath"
	resourcePath := "/resource"

	completeRoutePath := generateRoutePaths(xWso2BasePath, basePath, resourcePath)
	// TODO: (VirajSalaka) check if it is possible to perform an equals operation instead of prefix
	if !strings.HasPrefix(completeRoutePath, "^/xWso2BasePath/resource") {
		t.Error("The generated path should contain xWso2BasePath as a prefix if xWso2Basepath is available.")
	}

	xWso2BasePath = "/xWso2BasePath/"
	if !strings.HasPrefix(completeRoutePath, "^/xWso2BasePath/resource") {
		t.Error("The generated path should not contain the trailing '\\' of xWso2BasePath property within the generated route path.")
	}

	xWso2BasePath = ""
	completeRoutePath = generateRoutePaths(xWso2BasePath, basePath, resourcePath)
	if !strings.HasPrefix(completeRoutePath, "^/basePath/resource") {
		t.Error("The generated path should contain basePath as a prefix if xWso2Basepath is unavailable.")
	}
}

func TestCreateRoute(t *testing.T) {
	// Tested features
	// 1. RouteAction (Substitution involved) when xWso2BasePath is provided
	// 2. RouteAction (No substitution) config when xWso2BasePath is empty
	// 3. If HostRewriteSpecifier is set to Auto rewrite
	// 4. Method header regex matcher
	vHost := "localhost"
	xWso2BasePath := "/xWso2BasePath"
	basePath := "/basepath"
	title := "WSO2"
	apiType := "HTTP"
	endpoint := model.Endpoint{
		Host:     "abc.com",
		Basepath: basePath,
		URLType:  "http",
		Port:     80,
		RawURL:   "http://abc.com",
	}
	version := "1.0"
	resourceWithGet := model.CreateMinimalDummyResourceForTests("/resourcePath", []*model.Operation{model.NewOperation("GET", nil, nil)},
		"resource_operation_id", []model.Endpoint{}, []model.Endpoint{})
	resourceWithGetPost := model.CreateMinimalDummyResourceForTests("/resourcePath", []*model.Operation{model.NewOperation("GET", nil, nil), model.NewOperation("POST", nil, nil)},
		"resource_operation_id", []model.Endpoint{}, []model.Endpoint{})
	clusterName := "resource_operation_id"
	hostRewriteSpecifier := &routev3.RouteAction_AutoHostRewrite{
		AutoHostRewrite: &wrapperspb.BoolValue{
			Value: true,
		},
	}
	clusterSpecifier := &routev3.RouteAction_ClusterHeader{
		ClusterHeader: clusterHeaderName,
	}
	regexRewriteWithXWso2BasePath := &envoy_type_matcherv3.RegexMatchAndSubstitute{
		Pattern: &envoy_type_matcherv3.RegexMatcher{
			Regex: "^/xWso2BasePath/resourcePath(/{0,1})",
		},
		Substitution: "/basepath/resourcePath",
	}

	UpgradeConfigsDisabled := []*routev3.RouteAction_UpgradeConfig{{
		UpgradeType: "websocket",
		Enabled:     &wrappers.BoolValue{Value: false},
	}}

	TimeOutConfig := ptypes.DurationProto(60 * time.Second)

	IdleTimeOutConfig := ptypes.DurationProto(300 * time.Second)

	expectedRouteActionWithXWso2BasePath := &routev3.Route_Route{
		Route: &routev3.RouteAction{
			HostRewriteSpecifier: hostRewriteSpecifier,
			RegexRewrite:         regexRewriteWithXWso2BasePath,
			ClusterSpecifier:     clusterSpecifier,
			UpgradeConfigs:       UpgradeConfigsDisabled,
			Timeout:              TimeOutConfig,
			IdleTimeout:          IdleTimeOutConfig,
			RateLimits: []*routev3.RateLimit{
				{
					Actions: []*routev3.RateLimit_Action{
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: "organization",
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForOrganization,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: "subscription",
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForSubscription,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: "policy",
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForUsagePolicy,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
					},
				},
				{
					Actions: []*routev3.RateLimit_Action{
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: DescriptorKeyForOrganization,
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForOrganization,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: DescriptorKeyForSubscription,
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForSubscription,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
						{
							ActionSpecifier: &routev3.RateLimit_Action_Metadata{
								Metadata: &routev3.RateLimit_Action_MetaData{
									DescriptorKey: DescriptorKeyForPolicy,
									MetadataKey: &metadatav3.MetadataKey{
										Key: extAuthzFilterName,
										Path: []*metadatav3.MetadataKey_PathSegment{
											{
												Segment: &metadatav3.MetadataKey_PathSegment_Key{
													Key: descriptorMetadataKeyForUsagePolicy,
												},
											},
										},
									},
									Source:       routev3.RateLimit_Action_MetaData_DYNAMIC,
									SkipIfAbsent: true,
								},
							},
						},
						{
							ActionSpecifier: &routev3.RateLimit_Action_GenericKey_{
								GenericKey: &routev3.RateLimit_Action_GenericKey{
									DescriptorKey:   "burst",
									DescriptorValue: "enabled",
								},
							},
						},
					},
				},
			},
		},
	}

	expectedRouteActionWithoutXWso2BasePath := &routev3.Route_Route{
		Route: &routev3.RouteAction{
			HostRewriteSpecifier: hostRewriteSpecifier,
			ClusterSpecifier:     clusterSpecifier,
		},
	}

	generatedRouteWithXWso2BasePath := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version,
		endpoint.Basepath, resourceWithGet.GetPath(), resourceWithGet.GetMethodList(), clusterName, nil, false))
	assert.NotNil(t, generatedRouteWithXWso2BasePath, "Route should not be null.")
	assert.Equal(t, expectedRouteActionWithXWso2BasePath, generatedRouteWithXWso2BasePath.Action,
		"Route generation mismatch when xWso2BasePath option is provided.")
	assert.NotNil(t, generatedRouteWithXWso2BasePath.GetMatch().Headers, "Headers property should not be null")
	assert.Equal(t, "^(GET|OPTIONS)$", generatedRouteWithXWso2BasePath.GetMatch().Headers[0].GetStringMatch().GetSafeRegex().Regex,
		"Assigned HTTP Method Regex is incorrect when single method is available.")

	generatedRouteWithoutXWso2BasePath := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, "", version,
		endpoint.Basepath, resourceWithGetPost.GetPath(), resourceWithGetPost.GetMethodList(), clusterName, nil, false))
	assert.NotNil(t, generatedRouteWithoutXWso2BasePath, "Route should not be null")
	assert.NotNil(t, generatedRouteWithoutXWso2BasePath.GetMatch().Headers, "Headers property should not be null")
	assert.Equal(t, "^(GET|POST|OPTIONS)$", generatedRouteWithoutXWso2BasePath.GetMatch().Headers[0].GetStringMatch().GetSafeRegex().Regex,
		"Assigned HTTP Method Regex is incorrect when multiple methods are available.")

	assert.Equal(t, expectedRouteActionWithoutXWso2BasePath, generatedRouteWithoutXWso2BasePath.Action,
		"Route generation mismatch when xWso2BasePath option is provided")

}

func TestCreateRouteClusterSpecifier(t *testing.T) {
	// Tested features
	// 1. If the cluster for route is defined correctly depending on prodution only, sandbox only or both.

	// In this test case, the extAuthz context variables are not tested
	prodClusterName := "prodCluster"

	vHost := "localhost"
	xWso2BasePath := "/xWso2BasePath"
	endpointBasePath := "/basepath"
	title := "WSO2"
	version := "1.0.0"
	apiType := "HTTP"

	resourceWithGet := model.CreateMinimalDummyResourceForTests("/resourcePath", []*model.Operation{model.NewOperation("GET", nil, nil)},
		"resource_operation_id", []model.Endpoint{}, []model.Endpoint{})

	routeWithProdEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, endpointBasePath,
		resourceWithGet.GetPath(), resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithProdEp, "Route should not be null")
	assert.NotNil(t, routeWithProdEp.GetRoute().GetClusterHeader(), "Route Cluster Header should not be null.")
	assert.Empty(t, routeWithProdEp.GetRoute().GetCluster(), "Route Cluster Name should be empty.")
	assert.Equal(t, clusterHeaderName, routeWithProdEp.GetRoute().GetClusterHeader(), "Route Cluster Name mismatch.")

	routeWithSandEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, endpointBasePath,
		resourceWithGet.GetPath(), resourceWithGet.GetMethodList(), "", nil, false))
	assert.NotNil(t, routeWithSandEp, "Route should not be null")
	assert.NotNil(t, routeWithSandEp.GetRoute().GetClusterHeader(), "Route Cluster Header should not be null.")
	assert.Empty(t, routeWithSandEp.GetRoute().GetCluster(), "Route Cluster Name should be empty.")
	assert.Equal(t, clusterHeaderName, routeWithSandEp.GetRoute().GetClusterHeader(), "Route Cluster Name mismatch.")

	routeWithProdSandEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, endpointBasePath,
		resourceWithGet.GetPath(), resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithProdSandEp, "Route should not be null")
	assert.NotNil(t, routeWithProdSandEp.GetRoute().GetClusterHeader(), "Route Cluster Header should not be null.")
	assert.Empty(t, routeWithProdSandEp.GetRoute().GetCluster(), "Route Cluster Name should be empty.")
	assert.Equal(t, clusterHeaderName, routeWithProdSandEp.GetRoute().GetClusterHeader(), "Route Cluster Name mismatch.")

	// Test the same scenario with endpointBasePath as empty string and API Resource with root slash
	// If endpointBasepath is empty enforce the path to be "/" to avoid setting empty path to upstream.
	//   https://dev-us-east-azure/dlif/request-info/v1.0 -> https://backendhost/
	//   https://dev-us-east-azure/dlif/request-info/v1.0/ -> https://backendhost/
	routeWithRootSlash := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, "",
		"/", resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithRootSlash, "Route should not be null")
	assert.Equal(t, "^/xWso2BasePath/?", routeWithRootSlash.GetRoute().GetRegexRewrite().Pattern.Regex)
	assert.Equal(t, "/", routeWithRootSlash.GetRoute().GetRegexRewrite().Substitution)

	routeWithRootSlashWithWildcard := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, "",
		"/*", resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithRootSlashWithWildcard, "Route should not be null")
	assert.Equal(t, "^/xWso2BasePath/?", routeWithRootSlashWithWildcard.GetRoute().GetRegexRewrite().Pattern.Regex)
	assert.Equal(t, "/", routeWithRootSlashWithWildcard.GetRoute().GetRegexRewrite().Substitution)

	// if endpointBasepath is not empty, enforce the path to be the endpointBasepath and allow the downnstream to handle trailing slash.
	// if downstream sends the trailing slash, send the trailing slash to the upstream otherwise send the path without the trailing slash.
	//   https://dev-us-east-azure/dlif/request-info/v1.0 -> https://backendhost/context
	//   https://dev-us-east-azure/dlif/request-info/v1.0/ -> https://backendhost/context/
	routeWithRootSlashNonEmptyEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, "/foo",
		"/", resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithRootSlashNonEmptyEp, "Route should not be null")
	assert.Equal(t, "^/xWso2BasePath", routeWithRootSlashNonEmptyEp.GetRoute().GetRegexRewrite().Pattern.Regex)
	assert.Equal(t, "/foo", routeWithRootSlashNonEmptyEp.GetRoute().GetRegexRewrite().Substitution)

	routeWithRootSlashWithWildcardNonEmptyEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version, "/foo",
		"/*", resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithRootSlashWithWildcardNonEmptyEp, "Route should not be null")
	assert.Equal(t, "^/xWso2BasePath", routeWithRootSlashWithWildcardNonEmptyEp.GetRoute().GetRegexRewrite().Pattern.Regex)
	assert.Equal(t, "/foo", routeWithRootSlashWithWildcardNonEmptyEp.GetRoute().GetRegexRewrite().Substitution)
}

func TestCreateRouteExtAuthzContext(t *testing.T) {
	// Tested features
	// 1. The context variables inside extAuthzPerRoute configuration including
	// (prod/sand clustername, method regex, basePath, resourcePath, title, version)
	prodClusterName := "prodCluster"

	vHost := "localhost"
	xWso2BasePath := "/xWso2BasePath"
	endpointBasePath := "/basepath"
	title := "WSO2"
	version := "1.0.0"
	apiType := "HTTP"

	resourceWithGet := model.CreateMinimalDummyResourceForTests("/resourcePath", []*model.Operation{model.NewOperation("GET", nil, nil)},
		"resource_operation_id", []model.Endpoint{}, []model.Endpoint{})

	routeWithProdEp := createRoute(generateRouteCreateParamsForUnitTests(title, apiType, vHost, xWso2BasePath, version,
		endpointBasePath, resourceWithGet.GetPath(), resourceWithGet.GetMethodList(), prodClusterName, nil, false))
	assert.NotNil(t, routeWithProdEp, "Route should not be null")
	assert.NotNil(t, routeWithProdEp.GetTypedPerFilterConfig(), "TypedPerFilter config should not be null")
	assert.NotNil(t, routeWithProdEp.GetTypedPerFilterConfig()[wellknown.HTTPExternalAuthorization],
		"ExtAuthzPerRouteConfig should not be empty")

	extAuthPerRouteConfig := &extAuthService.ExtAuthzPerRoute{}
	err := routeWithProdEp.TypedPerFilterConfig[wellknown.HTTPExternalAuthorization].UnmarshalTo(extAuthPerRouteConfig)
	assert.Nilf(t, err, "Error while parsing ExtAuthzPerRouteConfig %v", extAuthPerRouteConfig)
	assert.NotEmpty(t, extAuthPerRouteConfig.GetCheckSettings(), "Check Settings per ext authz route should not be empty")
	assert.NotEmpty(t, extAuthPerRouteConfig.GetCheckSettings().ContextExtensions,
		"ContextExtensions per ext authz route should not be empty")

	contextExtensionMap := extAuthPerRouteConfig.GetCheckSettings().ContextExtensions
	assert.Equal(t, title, contextExtensionMap[apiNameContextExtension], "Title mismatch in route ext authz context.")
	assert.Equal(t, xWso2BasePath, contextExtensionMap[basePathContextExtension], "Basepath mismatch in route ext authz context.")
	assert.Equal(t, version, contextExtensionMap[apiVersionContextExtension], "Version mismatch in route ext authz context.")
	assert.Equal(t, "GET", contextExtensionMap[methodContextExtension], "Method mismatch in route ext authz context.")
	assert.Equal(t, prodClusterName, contextExtensionMap[prodClusterNameContextExtension],
		"Production Cluster mismatch in route ext authz context.")
}

func TestGenerateTLSCert(t *testing.T) {
	publicKeyPath := config.GetMgwHome() + "/adapter/security/localhost.pem"
	privateKeyPath := config.GetMgwHome() + "/adapter/security/localhost.key"

	tlsCert := generateTLSCert(privateKeyPath, publicKeyPath)

	assert.NotNil(t, tlsCert, "TLS Certificate should not be null")

	assert.NotNil(t, tlsCert.GetPrivateKey(), "Private Key should not be null in the TLS certificate")
	assert.NotNil(t, tlsCert.GetCertificateChain(), "Certificate chain should not be null in the TLS certificate")

	assert.Equal(t, tlsCert.GetPrivateKey().GetFilename(), privateKeyPath, "Private Key Value mismatch in the TLS Certificate")
	assert.Equal(t, tlsCert.GetCertificateChain().GetFilename(), publicKeyPath, "Certificate Chain Value mismatch in the TLS Certificate")
}

func TestGenerateRegex(t *testing.T) {

	type generateRegexTestItem struct {
		inputpath     string
		userInputPath string
		message       string
		isMatched     bool
	}
	dataItems := []generateRegexTestItem{
		{
			inputpath:     "/v2/pet/{petId}",
			userInputPath: "/v2/pet/5",
			message:       "when path parameter is provided end of the path",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}",
			userInputPath: "/v2/pet/5/",
			message:       "when the input path does not have tailing slash and user input path has trailing slash",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/",
			userInputPath: "/v2/pet/5",
			message:       "when the input path has tailing slash and user input path does not have trailing slash",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/",
			userInputPath: "/v2/pet/5/",
			message:       "when both the input path and user input path has trailing slash",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/info",
			userInputPath: "/v2/pet/5/info",
			message:       "when path parameter is provided in the middle of the path",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}",
			userInputPath: "/v2/pet/5",
			message:       "when path parameter is provided end of the path",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/tst/{petId}",
			userInputPath: "/v2/pet/5/tst/3",
			message:       "when multiple path parameter are provided",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}",
			userInputPath: "/v2/pet/5/test",
			message:       "when path parameter is provided end of the path and provide incorrect path",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/5",
			userInputPath: "/v2/pett/5",
			message:       "when provide a incorrect path",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/findById",
			userInputPath: "/v2/pet/findById?status=availabe",
			message:       "when query parameter is provided",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/findById",
			userInputPath: "/v2/pet/findByIdstatus=availabe",
			message:       "when query parameter is provided without ?",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/*",
			userInputPath: "/v2/pet/findByIdstatus=availabe",
			message:       "when the resource ends with *",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/*",
			userInputPath: "/v2/pet/",
			message:       "when the resource ends with *, empty string with / substitution fails.",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/*",
			userInputPath: "/v2/pet",
			message:       "when the resource ends with *, empty string substitution fails.",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/*",
			userInputPath: "/v2/pet/foo/bar",
			message:       "when the resource ends with *, multiple trailing slashes substitution fails.",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/*",
			userInputPath: "/v2/pet123",
			message:       "when the resource ends with *, trailing characters substitution passes",
			isMatched:     false,
		},
		{
			inputpath:     "/2.0/pet/{petId}/images/*",
			userInputPath: "/2x0/pet/123/images/123-foo.png",
			message:       "when the version contains dots, those dots should not matched with any character",
			isMatched:     false,
		},
		{
			inputpath:     "/v2.0/pet/{petId}/images/*",
			userInputPath: "/v2x0/pet/123/images/123-foo.png",
			message:       "when the version contains dots and starts with 'v', dots should not matched with any character",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/{petId}/images/*",
			userInputPath: "/v2/pet/123/images/123-foo.png",
			message:       "when the resource ends with * and path params in the middle passes",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/images/*",
			userInputPath: "/v2/pet123/images/123-foo.png",
			message:       "when the resource ends with * and path params in the middle fails",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/{petId}/images)/*",
			userInputPath: "/v2/pet/123/images)/123-foo.png",
			message:       "when the resource ends with *, special char in the path and path params in the middle passes",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/{petId}/images)/*",
			userInputPath: "/v2/pet/123/images/123-foo.png",
			message:       "when the resource ends with *, path params in the middle and special char in the path should exists",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/{petId}.api",
			userInputPath: "/v2/pet/findByIdstatus=availabe",
			message:       "when the resource path param suffixed",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/{petId}.api",
			userInputPath: "/v2/pet/pet1.api",
			message:       "when the resource path param suffixed",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/pet{petId}",
			userInputPath: "/v2/pet/findByIdstatus=availabe",
			message:       "when the resource ends with *",
			isMatched:     false,
		},
		{
			inputpath:     "/v2/pet/pet{petId}",
			userInputPath: "/v2/pet/pet1",
			message:       "when the resource ends with *",
			isMatched:     true,
		},
		{
			inputpath:     "/v2/pet/pet",
			userInputPath: "/v2/pet/pet?petId=12343",
			message:       "when the resource has query params",
			isMatched:     true,
		},
	}

	for _, item := range dataItems {
		resultPattern := generateRegex(item.inputpath)
		resultIsMatching, err := regexp.MatchString(resultPattern, item.userInputPath)
		if item.message == "when the resource ends with *" {
			log.Default().Println(resultPattern, item.userInputPath, err)
		}
		assert.Equal(t, item.isMatched, resultIsMatching, item.message,
			map[string]string{"inputpath": item.inputpath, "resultPattern": resultPattern, "userInputPath": item.userInputPath})
		assert.Nil(t, err)
	}
}

func TestGenerateSubstitutionString(t *testing.T) {
	type generateSubsStringTestItem struct {
		inputPath          string
		expectedSubsString string
		message            string
		shouldEqual        bool
	}
	dataItems := []generateSubsStringTestItem{
		{
			"/v2/pet",
			"/basepath/v2/pet",
			"when input path does not have a trailing slash",
			true,
		},
		{
			"/v2/pet/",
			"/basepath/v2/pet/",
			"when input path has a trailing slash",
			true,
		},
		{
			"/v2/pet/",
			"/basepath/v2/pet",
			"when input path has a trailing slash",
			false,
		},
		{
			"/v2/pet/{petId}",
			"/basepath/v2/pet/\\1",
			"when input path has a path param",
			true,
		},
		{
			"/v2/pet/{petId}/",
			"/basepath/v2/pet/\\1/",
			"when input path has a path param and trailing slash",
			true,
		},
		{
			"/v2/pet/{petId}/info",
			"/basepath/v2/pet/\\1/info",
			"when input path has a path param in the middle of the path",
			true,
		},
		{
			"/v2/pet/{petId}/test/{petId}",
			"/basepath/v2/pet/\\1/test/\\2",
			"when input path has a two path params",
			true,
		},
		{
			"/v2/*",
			"/basepath/v2",
			"when input path has a wildcard at the end",
			true,
		},
		{
			"/v2/{petId}/*",
			"/basepath/v2/\\1",
			"when input path has a path param and a wildcard at the end",
			true,
		},
		{
			"/v2.1.1/{petId}/*",
			"/basepath/v2.1.1/\\1",
			"when input path has sem version, a path param and a wildcard at the end",
			true,
		},
		{
			"/v2.1.1/{petId}/*",
			"/basepath/v2.1.2/\\1",
			"when input path has sem version, a path param and a wildcard at the end with not matching sem version",
			false,
		},
		{
			"/v2.1.1/{petId}/hello)/*",
			"/basepath/v2.1.1/\\1/hello)",
			"when input path has sem version, special char in the path, a path param and a wildcard at the end",
			true,
		},
		{
			"/v2.1.1/{petId}/hello)/*",
			"/basepath/v2.1.1/\\1/hello\\)",
			"when input path has sem version, special char in the path, a path param and a wildcard at the end with not matching special char",
			false,
		},
	}
	for _, item := range dataItems {
		generatedSubstitutionString := generateSubstitutionString(item.inputPath, "/basepath")
		if item.shouldEqual {
			assert.Equal(t, item.expectedSubsString, generatedSubstitutionString, item.message)
		} else {
			assert.NotEqual(t, item.expectedSubsString, generatedSubstitutionString, item.message)
		}
	}
}

func TestGenerateRegexSegment(t *testing.T) {

	type generateRegexSegmentTestItem struct {
		inputPath    string
		regexSegment string
		message      string
		shouldEqual  bool
	}
	dataItems := []generateRegexSegmentTestItem{
		{
			inputPath:    "/v2/pet/",
			regexSegment: "/v2/pet(/{0,1})",
			message:      "when the input path has a trailing slash",
			shouldEqual:  true,
		},
		{
			inputPath:    "/v2/pet",
			regexSegment: "/v2/pet(/{0,1})",
			message:      "when the input path does not have a trailing slash",
			shouldEqual:  true,
		},
		{
			inputPath:    "/v2/pet/{petId}",
			regexSegment: "/v2/pet/([^/]+)(/{0,1})",
			message:      "when the input path has a path param and does not have a trailing slash",
			shouldEqual:  true,
		},
		{
			inputPath:    "/v2/pet/{petId}/",
			regexSegment: "/v2/pet/([^/]+)(/{0,1})",
			message:      "when the input path has a path param and a trailing slash",
			shouldEqual:  true,
		},
		{
			inputPath:    "/v2/pet/{petId}/test/{petId}",
			regexSegment: "/v2/pet/([^/]+)/test/([^/]+)(/{0,1})",
			message:      "when the input path has two path params",
			shouldEqual:  true,
		},
		{
			inputPath:    "/v2/pet/*",
			regexSegment: "/v2/pet((/(.*))*)",
			message:      "when the input path ends with *",
			shouldEqual:  true,
		},
	}

	for _, item := range dataItems {
		generatedPathRegexSegment := generatePathRegexSegment(item.inputPath, false)
		isEqual := generatedPathRegexSegment == item.regexSegment
		assert.Equal(t, item.shouldEqual, isEqual, item.message)
	}
}

func TestCreateUpstreamTLSContext(t *testing.T) {
	certFilePath := config.GetMgwHome() + "/../adapter/test-resources/envoycodegen/certs/testcrt.crt"
	certByteArr, err := ioutil.ReadFile(certFilePath)
	assert.Nil(t, err, "Error while reading the certificate : "+certFilePath)
	defaultMgwKeyPath := "/home/wso2/security/keystore/mg.key"
	defaultMgwCertPath := "/home/wso2/security/keystore/mg.pem"
	defaultCipherArray := "ECDHE-ECDSA-AES128-GCM-SHA256, ECDHE-RSA-AES128-GCM-SHA256, ECDHE-ECDSA-AES128-SHA," +
		" ECDHE-RSA-AES128-SHA, AES128-GCM-SHA256, AES128-SHA, ECDHE-ECDSA-AES256-GCM-SHA384, ECDHE-RSA-AES256-GCM-SHA384," +
		" ECDHE-ECDSA-AES256-SHA, ECDHE-RSA-AES256-SHA, AES256-GCM-SHA384, AES256-SHA"
	defaultCACertPath := "/etc/ssl/certs/ca-certificates.crt"
	hostNameAddress := &corev3.Address{Address: &corev3.Address_SocketAddress{
		SocketAddress: &corev3.SocketAddress{
			Address:  "abc.com",
			Protocol: corev3.SocketAddress_TCP,
			PortSpecifier: &corev3.SocketAddress_PortValue{
				PortValue: uint32(2384),
			},
		},
	}}

	tlsCert := generateTLSCert(defaultMgwKeyPath, defaultMgwCertPath)
	upstreamTLSContextWithCerts := createUpstreamTLSContext(certByteArr, hostNameAddress)
	upstreamTLSContextWithoutCerts := createUpstreamTLSContext(nil, hostNameAddress)

	assert.NotEmpty(t, upstreamTLSContextWithCerts, "Upstream TLS Context should not be null when certs provided")
	assert.NotEmpty(t, upstreamTLSContextWithCerts.CommonTlsContext, "CommonTLSContext should not be "+
		"null when certs provided")
	assert.NotEmpty(t, upstreamTLSContextWithCerts.CommonTlsContext.TlsParams, "TlsParams should not be "+
		"null when certs provided")
	// tested against default TLS Parameters
	assert.Equal(t, tlsv3.TlsParameters_TLSv1_2, upstreamTLSContextWithCerts.CommonTlsContext.TlsParams.TlsMaximumProtocolVersion,
		"TLS maximum parameter mismatch")
	assert.Equal(t, tlsv3.TlsParameters_TLSv1_1, upstreamTLSContextWithCerts.CommonTlsContext.TlsParams.TlsMinimumProtocolVersion,
		"TLS minimum parameter mismatch")

	assert.Equal(t, defaultCipherArray, strings.Join(upstreamTLSContextWithCerts.CommonTlsContext.TlsParams.CipherSuites, ", "), "cipher suites mismatch")
	// the microgateway's certificate will be provided all the time. (For mutualSSL when required)
	assert.NotEmpty(t, upstreamTLSContextWithCerts.CommonTlsContext.TlsCertificates, "TLScerts should not be null")
	assert.Equal(t, tlsCert, upstreamTLSContextWithCerts.CommonTlsContext.TlsCertificates[0], "TLScert mismatch")
	assert.Equal(t, certByteArr, upstreamTLSContextWithCerts.CommonTlsContext.GetValidationContext().GetTrustedCa().GetInlineBytes(),
		"validation context certificate mismatch")
	assert.Equal(t, defaultCACertPath, upstreamTLSContextWithoutCerts.CommonTlsContext.GetValidationContext().GetTrustedCa().GetFilename(),
		"validation context certificate filepath mismatch")
	assert.NotEmpty(t, upstreamTLSContextWithCerts.CommonTlsContext.GetValidationContext().GetMatchTypedSubjectAltNames(),
		"Subject Alternative Names Should not be empty.")
	assert.Equal(t, "abc.com", upstreamTLSContextWithCerts.CommonTlsContext.GetValidationContext().GetMatchTypedSubjectAltNames()[0].Matcher.GetExact(),
		"Upstream SAN mismatch.")
}

func TestGetCorsPolicy(t *testing.T) {

	corsConfigModel1 := &model.CorsConfig{
		Enabled: false,
	}

	corsConfigModel2 := &model.CorsConfig{
		Enabled:                       true,
		AccessControlAllowMethods:     []string{"GET", "POST"},
		AccessControlAllowHeaders:     []string{"X-TEST-HEADER1", "X-TEST-HEADER2"},
		AccessControlExposeHeaders:    []string{"X-Custom-Header"},
		AccessControlAllowOrigins:     []string{"http://test.com"},
		AccessControlAllowCredentials: true,
	}

	corsConfigModel3 := &model.CorsConfig{
		Enabled:                   true,
		AccessControlAllowMethods: []string{"GET"},
		AccessControlAllowOrigins: []string{"http://test1.com", "http://test2.com"},
	}

	// Test the configuration when cors is disabled.
	corsPolicy1 := getCorsPolicy(corsConfigModel1)
	assert.Nil(t, corsPolicy1, "Cors Policy should be null.")

	// Test configuration when all the fields are provided.
	corsPolicy2 := getCorsPolicy(corsConfigModel2)
	assert.NotNil(t, corsPolicy2, "Cors Policy should not be null.")
	// To make sure that the allow headers in the config passed is not modified.
	assert.Equal(t, 2, len(corsConfigModel2.AccessControlAllowHeaders), "Cors Config is modified which is not supposed to be modified.")
	assert.NotEmpty(t, corsPolicy2.GetAllowOriginStringMatch(), "Cors Allowded Origins should not be null.")
	assert.Equal(t, "http://test.com",
		corsPolicy2.GetAllowOriginStringMatch()[0].GetExact(),
		"Cors Allowed Origin Header mismatch")
	assert.NotNil(t, corsPolicy2.GetAllowMethods())
	assert.Equal(t, "GET, POST", corsPolicy2.GetAllowMethods(), "Cors allow methods mismatch.")
	assert.NotNil(t, corsPolicy2.GetAllowHeaders(), "Cors Allowed headers should not be null.")
	assert.Equal(t, "X-TEST-HEADER1, X-TEST-HEADER2, x-choreo-test-session-id", corsPolicy2.GetAllowHeaders(), "Cors Allow headers mismatch")
	assert.NotNil(t, corsPolicy2.GetExposeHeaders(), "Cors Expose headers should not be null.")
	assert.Equal(t, "X-Custom-Header", corsPolicy2.GetExposeHeaders(), "Cors Expose headers mismatch")
	assert.True(t, corsPolicy2.GetAllowCredentials().GetValue(), "Cors Access Allow Credentials should be true")

	// Test the configuration when headers configuration is not provided.
	corsPolicy3 := getCorsPolicy(corsConfigModel3)
	assert.NotNil(t, corsPolicy3, "Cors Policy should not be null.")
	assert.Equal(t, "x-choreo-test-session-id", corsPolicy3.GetAllowHeaders(), "Cors Allow headers mismatch")
	assert.Empty(t, corsPolicy3.GetExposeHeaders(), "Cors Expose Headers should be null.")
	assert.NotEmpty(t, corsPolicy3.GetAllowOriginStringMatch(), "Cors Allowded Origins should not be null.")
	assert.Equal(t, "http://test1.com",
		corsPolicy3.GetAllowOriginStringMatch()[0].GetExact(),
		"Cors Allowed Origin Header mismatch")
	assert.Equal(t, "http://test2.com",
		corsPolicy3.GetAllowOriginStringMatch()[1].GetExact(),
		"Cors Allowed Origin Header mismatch")
	assert.Empty(t, corsPolicy3.GetAllowCredentials(), "Allow Credential property should not be assigned.")

	// Route without CORS configuration
	routeWithoutCors := createRoute(generateRouteCreateParamsForUnitTests("test", "HTTP", "localhost", "/test", "1.0.0", "/test",
		"/testPath", []string{"GET"}, "test-cluster", nil, false))
	corsConfig1 := &cors_filter_v3.CorsPolicy{}
	err := routeWithoutCors.GetTypedPerFilterConfig()[wellknown.CORS].UnmarshalTo(corsConfig1)

	assert.Nilf(t, err, "Error while parsing Cors Configuration %v", corsConfig1)
	assert.Empty(t, corsConfig1.GetAllowHeaders(), "Cors AllowHeaders should be empty.")
	assert.Empty(t, corsConfig1.GetAllowCredentials(), "Cors AllowCredentials should be empty.")
	assert.Empty(t, corsConfig1.GetAllowMethods(), "Cors AllowMethods should be empty.")
	assert.Empty(t, corsConfig1.GetAllowOriginStringMatch(), "Cors AllowOriginStringMatch should be empty.")
	assert.Empty(t, corsConfig1.GetExposeHeaders(), "Cors ExposeHeaders should be empty.")

	// Route with CORS configuration
	routeWithCors := createRoute(generateRouteCreateParamsForUnitTests("test", "HTTP", "localhost", "/test", "1.0.0", "/test",
		"/testPath", []string{"GET"}, "test-cluster", corsConfigModel3, false))
	corsConfig2 := &cors_filter_v3.CorsPolicy{}
	err = routeWithCors.GetTypedPerFilterConfig()[wellknown.CORS].UnmarshalTo(corsConfig2)

	assert.Nilf(t, err, "Error while parsing Cors Configuration %v", corsConfig2)
	assert.NotEmpty(t, corsConfig2.GetAllowOriginStringMatch(), "Cors AllowOriginStringMatch should not be empty.")
	assert.NotEmpty(t, corsConfig2.GetAllowMethods(), "Cors AllowMethods should not be empty.")
}

// TestGetCorsPolicyOriginsMatchedLiterally verifies that allowed origins are passed to Envoy as exact
// (literal) matchers, so that "*" and origins that look like patterns or contain regex metacharacters
// are not interpreted as regular expressions.
func TestGetCorsPolicyOriginsMatchedLiterally(t *testing.T) {
	origins := []string{
		"*",
		"https://*.example.com",
		"https://a.example.com:8443",
		"https://(a|b).example.com/[x]?+$^",
	}
	corsPolicy := getCorsPolicy(&model.CorsConfig{
		Enabled:                   true,
		AccessControlAllowOrigins: origins,
	})
	assert.NotNil(t, corsPolicy, "Cors Policy should not be null.")
	matchers := corsPolicy.GetAllowOriginStringMatch()
	assert.Equal(t, len(origins), len(matchers), "Cors Allowed Origins count mismatch.")
	for i, origin := range origins {
		assert.Equal(t, origin, matchers[i].GetExact(), "Cors Allowed Origin should be matched exactly.")
		assert.Nil(t, matchers[i].GetSafeRegex(), "Cors Allowed Origin should not be a regex matcher.")
		assert.False(t, matchers[i].GetIgnoreCase(), "Cors Allowed Origin match should be case sensitive.")
	}
}

// TestGetCorsPolicyOriginsRegexMatchFallback verifies that, when ENABLE_CORS_ORIGIN_REGEX_MATCH is
// enabled, allowed origins use the previous quoted SafeRegex matchers.
func TestGetCorsPolicyOriginsRegexMatchFallback(t *testing.T) {
	previous := corsOriginRegexMatchEnabled
	corsOriginRegexMatchEnabled = true
	defer func() { corsOriginRegexMatchEnabled = previous }()

	origins := []string{"*", "https://*.example.com", "https://a.example.com:8443"}
	corsPolicy := getCorsPolicy(&model.CorsConfig{
		Enabled:                   true,
		AccessControlAllowOrigins: origins,
	})
	assert.NotNil(t, corsPolicy, "Cors Policy should not be null.")
	matchers := corsPolicy.GetAllowOriginStringMatch()
	assert.Equal(t, len(origins), len(matchers), "Cors Allowed Origins count mismatch.")
	for i, origin := range origins {
		assert.Equal(t, regexp.QuoteMeta(origin), matchers[i].GetSafeRegex().GetRegex(),
			"Cors Allowed Origin should be a quoted regex.")
		assert.Empty(t, matchers[i].GetExact(), "Cors Allowed Origin should not be an exact matcher.")
	}
}

func TestIsCorsOriginRegexMatchEnabled(t *testing.T) {
	tests := []struct {
		value    string
		expected bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
		{"TRUE", true},
		{"invalid", false},
	}
	for _, test := range tests {
		t.Setenv(corsOriginRegexMatchEnvVar, test.value)
		assert.Equal(t, test.expected, isCorsOriginRegexMatchEnabled(),
			"Unexpected result for %s=%q", corsOriginRegexMatchEnvVar, test.value)
	}
}

func generateRouteCreateParamsForUnitTests(title string, apiType string, vhost string, xWso2Basepath string, version string, endpointBasepath string,
	resourcePathParam string, resourceMethods []string, prodClusterName string,
	corsConfig *model.CorsConfig, enableRSTRetry bool) *routeCreateParams {
	return &routeCreateParams{
		title:             title,
		apiType:           apiType,
		version:           version,
		vHost:             vhost,
		xWSO2BasePath:     xWso2Basepath,
		prodClusterName:   prodClusterName,
		endpointBasePath:  endpointBasepath,
		corsPolicy:        corsConfig,
		resourcePathParam: resourcePathParam,
		resourceMethods:   resourceMethods,
		enableRSTRetry:    enableRSTRetry,
	}
}
