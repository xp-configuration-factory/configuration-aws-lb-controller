// Package main generates the composition tests of AWSLBController.
//
// They pin the identity, the name and the spec of the three resources the function composes, and the status it writes on
// the XR. A field nobody expects fails them too.
package main

import (
	"fmt"
	"os"

	"sigs.k8s.io/yaml"

	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

func main() {
	tests := []metav1alpha1.CompositionTest{example()}
	tests = append(tests, observedPodIdentityTests()...)
	tests = append(tests, existingNames())
	tests = append(tests, clusterTests()...)
	tests = append(tests, everyParameter())
	tests = append(tests, chartTests()...)
	tests = append(tests, emptyValues())

	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// example renders the shipped example, with a PodIdentity that is Ready and reports its cluster and its role.
func example() metav1alpha1.CompositionTest {
	const (
		clusterName = "configuration-aws-lb-controller-c8ck8"
		roleArn     = "arn:aws:iam::123456789012:role/configuration-aws-lb-controller-x7k2p"
	)
	return testCase{
		name:   "test-awslbcontroller",
		xrPath: "examples/awslbcontroller/example.yaml",
		xrName: "configuration-aws-lb-controller",
		observed: []object{observedPodIdentity(object{
			"conditions":  ready(),
			"podIdentity": object{"clusterName": clusterName, "roleArn": roleArn},
		})},
		podIdentity: podIdentity(object{
			"providerConfigName": "default",
			"region":             "us-west-2",
			"clusterNameSelector": exactly(object{
				"matchLabels": exactly(object{"crossplane.io/composite": "configuration-aws-lb-controller"}),
			}),
		}),
		release: release(defaultChart(),
			object{"clusterName": clusterName, "replicaCount": 2, "vpcId": "vpc-12345678"},
			object{
				"managementPolicies": []string{"*"},
				"providerConfigRef":  exactly(object{"kind": "ProviderConfig", "name": "configuration-aws-lb-controller"}),
			},
		),
		status: object{"clusterName": clusterName, "roleArn": roleArn},
	}.build()
}

// observedPodIdentityTests: the release follows the status of the PodIdentity, the cluster name as soon as it is known, the
// replicas once Ready. So does the status of the XR: each field as soon as the PodIdentity reports it, which has a null
// until then.
func observedPodIdentityTests() []metav1alpha1.CompositionTest {
	const roleArn = "arn:aws:iam::123456789012:role/role-only"
	return []metav1alpha1.CompositionTest{
		testCase{
			name:        "minimal",
			parameters:  object{"helm": object{}},
			podIdentity: minimalPodIdentity(nil),
			release:     minimalRelease(),
		}.build(),
		testCase{
			name:        "podidentity-without-status",
			parameters:  object{"helm": object{}},
			observed:    []object{observedPodIdentity(object{})},
			podIdentity: minimalPodIdentity(nil),
			release:     minimalRelease(),
		}.build(),
		testCase{
			name:       "podidentity-reports-nothing-yet",
			parameters: object{"helm": object{}},
			observed: []object{observedPodIdentity(object{
				"conditions":  notReady(),
				"podIdentity": object{"clusterName": nil, "roleArn": nil},
			})},
			podIdentity: minimalPodIdentity(nil),
			release:     minimalRelease(),
		}.build(),
		testCase{
			name:       "podidentity-not-ready",
			parameters: object{"helm": object{}},
			observed: []object{observedPodIdentity(object{
				"conditions":  notReady(),
				"podIdentity": object{"clusterName": "cluster-not-ready", "roleArn": nil},
			})},
			podIdentity: minimalPodIdentity(nil),
			release: release(defaultChart(),
				object{"clusterName": "cluster-not-ready", "replicaCount": 0},
				object{"managementPolicies": []string{"*"}},
			),
			status: object{"clusterName": "cluster-not-ready"},
		}.build(),
		testCase{
			name:       "podidentity-without-cluster-name",
			parameters: object{"helm": object{}},
			observed: []object{observedPodIdentity(object{
				"conditions":  notReady(),
				"podIdentity": object{"clusterName": nil, "roleArn": roleArn},
			})},
			podIdentity: minimalPodIdentity(nil),
			release:     minimalRelease(),
			status:      object{"roleArn": roleArn},
		}.build(),
		testCase{
			name:        "podidentity-ready-without-cluster-name",
			parameters:  object{"helm": object{}},
			observed:    []object{observedPodIdentity(object{"conditions": ready()})},
			podIdentity: minimalPodIdentity(nil),
			release: release(defaultChart(),
				object{"replicaCount": 2},
				object{"managementPolicies": []string{"*"}},
			),
		}.build(),
	}
}

// existingNames: resources that exist under fixed names keep them. Without observed resources, as in "minimal", all three
// names are generated from the XR's, so that a namespace holds more than one AWSLBController.
func existingNames() metav1alpha1.CompositionTest {
	return testCase{
		name:        "existing-names",
		parameters:  object{"helm": object{}},
		observed:    []object{observedPodIdentity(object{}), observedRelease(), observedUsage()},
		podIdentity: minimalPodIdentity(nil),
		release:     minimalRelease(),
	}.build()
}

// clusterTests: each way to name the cluster is for the PodIdentity alone. The release takes the name from its status.
func clusterTests() []metav1alpha1.CompositionTest {
	return []metav1alpha1.CompositionTest{
		testCase{
			name:        "cluster-name",
			parameters:  object{"helm": object{}, "clusterName": "cluster-by-name"},
			podIdentity: minimalPodIdentity(object{"clusterName": "cluster-by-name"}),
			release:     minimalRelease(),
		}.build(),
		testCase{
			name: "cluster-name-ref",
			parameters: object{
				"helm": object{},
				"clusterNameRef": object{
					"name":   "cluster-by-ref",
					"policy": object{"resolution": "Optional", "resolve": "Always"},
				},
			},
			podIdentity: minimalPodIdentity(object{
				"clusterNameRef": exactly(object{
					"name":   "cluster-by-ref",
					"policy": exactly(object{"resolution": "Optional", "resolve": "Always"}),
				}),
			}),
			release: minimalRelease(),
		}.build(),
		testCase{
			name: "cluster-name-selector",
			parameters: object{
				"helm": object{},
				"clusterNameSelector": object{
					"matchControllerRef": false,
					"matchLabels":        object{"team": "edge", "tier": "blue"},
					"policy":             object{"resolution": "Optional", "resolve": "IfNotPresent"},
				},
			},
			podIdentity: minimalPodIdentity(object{
				"clusterNameSelector": exactly(object{
					"matchControllerRef": false,
					"matchLabels":        exactly(object{"team": "edge", "tier": "blue"}),
					"policy":             exactly(object{"resolution": "Optional", "resolve": "IfNotPresent"}),
				}),
			}),
			release: minimalRelease(),
		}.build(),
		testCase{
			name: "cluster-name-all-three-ways",
			parameters: object{
				"helm":                object{},
				"clusterName":         "cluster-one",
				"clusterNameRef":      object{"name": "cluster-two"},
				"clusterNameSelector": object{"matchLabels": object{"cluster": "three"}},
			},
			podIdentity: minimalPodIdentity(object{
				"clusterName":         "cluster-one",
				"clusterNameRef":      exactly(object{"name": "cluster-two"}),
				"clusterNameSelector": exactly(object{"matchLabels": exactly(object{"cluster": "three"})}),
			}),
			release: minimalRelease(),
		}.build(),
	}
}

// everyParameter sets every other parameter to a value that is neither its default nor the example's.
func everyParameter() metav1alpha1.CompositionTest {
	return testCase{
		name:      "every-parameter",
		xrName:    "ingress",
		namespace: "team-a",
		parameters: object{
			"region":             "eu-north-1",
			"vpcId":              "vpc-0a1b2c3d",
			"managementPolicies": []string{"Observe"},
			"providerConfigName": "other",
			"helm": object{
				"providerConfigName": "other-cluster",
				"chart": object{
					"name":    "other-chart",
					"repo":    "https://charts.example.org",
					"version": "1.9.0",
				},
			},
		},
		podIdentity: podIdentity(object{
			"managementPolicies": []string{"Observe"},
			"providerConfigName": "other",
			"region":             "eu-north-1",
		}),
		release: release(
			object{"name": "other-chart", "repository": "https://charts.example.org", "version": "1.9.0"},
			object{"replicaCount": 0, "vpcId": "vpc-0a1b2c3d"},
			object{
				"managementPolicies": []string{"Observe"},
				"providerConfigRef":  exactly(object{"kind": "ProviderConfig", "name": "other-cluster"}),
			},
		),
	}.build()
}

// chartTests: a chart that is written in part keeps the default name and repository. Its version has no default: without
// one, Helm takes the newest. "minimal" has the defaults of an XR that writes no chart.
func chartTests() []metav1alpha1.CompositionTest {
	return []metav1alpha1.CompositionTest{
		testCase{
			name:        "chart-version-only",
			parameters:  object{"helm": object{"chart": object{"version": "1.9.0"}}},
			podIdentity: minimalPodIdentity(nil),
			release: release(
				object{
					"name":       "aws-load-balancer-controller",
					"repository": "https://aws.github.io/eks-charts",
					"version":    "1.9.0",
				},
				object{"replicaCount": 0},
				object{"managementPolicies": []string{"*"}},
			),
		}.build(),
		testCase{
			name: "chart-without-version",
			parameters: object{"helm": object{"chart": object{
				"name": "mirrored-chart",
				"repo": "https://mirror.example.org",
			}}},
			podIdentity: minimalPodIdentity(nil),
			release: release(
				object{"name": "mirrored-chart", "repository": "https://mirror.example.org"},
				object{"replicaCount": 0},
				object{"managementPolicies": []string{"*"}},
			),
		}.build(),
	}
}

// emptyValues: an empty value is left out or replaced by the default, but for the region and the PodIdentity's
// managementPolicies.
func emptyValues() metav1alpha1.CompositionTest {
	return testCase{
		name: "empty-values",
		parameters: object{
			"region":              "",
			"vpcId":               "",
			"clusterName":         "",
			"clusterNameSelector": object{},
			"managementPolicies":  []string{},
			"providerConfigName":  "",
			"helm":                object{"providerConfigName": ""},
		},
		podIdentity: podIdentity(object{
			"managementPolicies": []string{},
			"providerConfigName": "default",
			"region":             "",
		}),
		release: minimalRelease(),
	}.build()
}
