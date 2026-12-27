package main

import (
	"fmt"
	"maps"
	"slices"
)

const (
	platformAPIVersion = "aws.platform.upbound.io/v1alpha1"
	helmAPIVersion     = "helm.m.crossplane.io/v1beta1"
	usageAPIVersion    = "protection.crossplane.io/v1beta1"

	// The composition resource names. They tie a resource that exists to the function's output: another name replaces the
	// resource.
	podIdentityName = "podidentity"
	releaseName     = "helmrelease"
	usageName       = "usage-eks-by-awslbcontroller"

	resourceNameAnnotation = "crossplane.io/composition-resource-name"
	externalNameAnnotation = "crossplane.io/external-name"

	// exactKeys lists every key an object has.
	exactKeys = "(sort(keys(@)))"
)

// An object is a resource, or a part of one, as a plain map: unlike the typed models it can carry an expression key.
type object = map[string]any

// exactly expects these fields and no others.
func exactly(fields object) object {
	return merge(fields, object{exactKeys: slices.Sorted(maps.Keys(fields))})
}

// exactlyWithConditions expects a status with these fields and no others, not even as null, next to the conditions, which
// Crossplane writes.
func exactlyWithConditions(fields object) object {
	keys := append(slices.Collect(maps.Keys(fields)), "conditions")
	slices.Sort(keys)
	return merge(fields, object{exactKeys: keys})
}

// merge returns a with the fields of b added. For a field in both, b's value is used.
func merge(a, b object) object {
	out := make(object, len(a)+len(b))
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}

// metadata is that of a resource without an external name, which belongs to the provider. The expression stands beside the
// annotations: inside them it would turn off the match on the composition resource name.
func metadata(resourceName string) object {
	return object{
		"annotations": object{resourceNameAnnotation: resourceName},
		fmt.Sprintf("(annotations.%q == null)", externalNameAnnotation): true,
	}
}

// named adds the expected metadata.name: that of the observed resource with the same composition resource name, or without
// one the name Crossplane generates, `<XR>-` and 12 characters.
func named(resource object, xrName string, observed []object) object {
	name := object{
		fmt.Sprintf("(starts_with(name, '%s-'))", xrName): true,
		"(length(name))": len(xrName) + 13,
	}
	for _, o := range observed {
		if resourceName(o) == resourceName(resource) {
			name = object{"name": o["metadata"].(object)["name"]}
		}
	}
	return merge(resource, object{"metadata": merge(resource["metadata"].(object), name)})
}

func resourceName(resource object) any {
	return resource["metadata"].(object)["annotations"].(object)[resourceNameAnnotation]
}

// podIdentity is the expected PodIdentity. The parameters are those that depend on the XR.
func podIdentity(parameters object) object {
	return object{
		"apiVersion": platformAPIVersion,
		"kind":       "PodIdentity",
		"metadata":   metadata(podIdentityName),
		"spec": exactly(object{
			"parameters": exactly(merge(parameters, object{
				"serviceAccount": exactly(object{"name": "aws-load-balancer-controller", "namespace": "kube-system"}),
				"inlinePolicy":   []object{exactly(object{"name": "aws-lb-controller-policy", "policy": inlinePolicy})},
			})),
		}),
	}
}

// minimalPodIdentity is what the smallest XR, `helm: {}`, renders, with the parameters that another XR adds.
func minimalPodIdentity(added object) object {
	return podIdentity(merge(object{"providerConfigName": "default", "region": "us-west-2"}, added))
}

func defaultChart() object {
	return object{
		"name":       "aws-load-balancer-controller",
		"repository": "https://aws.github.io/eks-charts",
		"version":    "1.8.3",
	}
}

// release is the expected Release. The values are those besides the service account, and spec has the fields that depend on
// the XR.
func release(chart, values, spec object) object {
	return object{
		"apiVersion": helmAPIVersion,
		"kind":       "Release",
		// The external name is the name of the Helm release in the cluster: another one would install a second controller.
		"metadata": object{"annotations": object{
			resourceNameAnnotation: releaseName,
			externalNameAnnotation: "helmrelease",
		}},
		"spec": exactly(merge(spec, object{
			"forProvider": exactly(object{
				"chart":     exactly(chart),
				"namespace": "kube-system",
				"values": exactly(merge(values, object{
					"serviceAccount": exactly(object{"name": "aws-load-balancer-controller"}),
				})),
			}),
			"rollbackLimit": 3,
		})),
	}
}

// minimalRelease is what the smallest XR renders before the PodIdentity reports anything.
func minimalRelease() object {
	return release(defaultChart(), object{"replicaCount": 0}, object{"managementPolicies": []string{"*"}})
}

// usage is the expected Usage, the same for every XR.
func usage() object {
	return object{
		"apiVersion": usageAPIVersion,
		"kind":       "Usage",
		"metadata":   metadata(usageName),
		"spec": exactly(object{
			"replayDeletion": true,
			"by": exactly(object{
				"apiVersion":       helmAPIVersion,
				"kind":             "Release",
				"resourceSelector": exactly(object{"matchControllerRef": true}),
			}),
			"of": exactly(object{
				"apiVersion": platformAPIVersion,
				"kind":       "EKS",
				"resourceSelector": exactly(object{
					"matchLabels": exactly(object{"platform.upbound.io/deletion-ordering": "enabled"}),
				}),
			}),
		}),
	}
}
