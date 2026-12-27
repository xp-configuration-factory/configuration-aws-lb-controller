package main

import "github.com/crossplane/function-sdk-go/resource"

// clusterUsage keeps the EKS cluster until the controller is uninstalled. The
// cluster isn't composed by this XR: it is found by its label.
type clusterUsage struct{ noValidate }

func (clusterUsage) Build(*input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyClusterUsage: map[string]any{
			"apiVersion": "protection.crossplane.io/v1beta1",
			"kind":       "Usage",
			"spec": map[string]any{
				"replayDeletion": true,
				"by": map[string]any{
					"apiVersion":       "helm.m.crossplane.io/v1beta1",
					"kind":             "Release",
					"resourceSelector": map[string]any{"matchControllerRef": true},
				},
				"of": map[string]any{
					"apiVersion": "aws.platform.upbound.io/v1alpha1",
					"kind":       "EKS",
					"resourceSelector": map[string]any{
						"matchLabels": map[string]any{"platform.upbound.io/deletion-ordering": "enabled"},
					},
				},
			},
		},
	})
	return built{resources: resources}, err
}
