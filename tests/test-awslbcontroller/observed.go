package main

// observedPodIdentity is the PodIdentity as the cluster has it. It is only observed with a name and in the XR's namespace.
// Its region is no XR's here: the function must read nothing but its status.
func observedPodIdentity(status object) object {
	return object{
		"apiVersion": platformAPIVersion,
		"kind":       "PodIdentity",
		"metadata": object{
			"name":        "podidentity",
			"namespace":   "default",
			"annotations": object{resourceNameAnnotation: podIdentityName},
		},
		"spec": object{"parameters": object{
			"region":         "eu-central-1",
			"serviceAccount": object{"name": "aws-load-balancer-controller", "namespace": "kube-system"},
		}},
		"status": status,
	}
}

// observedRelease and observedUsage are the Release and the Usage as the cluster has them under the names that the function
// once gave them. provider-helm has set the external name of the Release to its name.
func observedRelease() object {
	return object{
		"apiVersion": helmAPIVersion,
		"kind":       "Release",
		"metadata": object{
			"name":      "helmrelease",
			"namespace": "default",
			"annotations": object{
				resourceNameAnnotation: releaseName,
				externalNameAnnotation: "helmrelease",
			},
		},
	}
}

func observedUsage() object {
	return object{
		"apiVersion": usageAPIVersion,
		"kind":       "Usage",
		"metadata": object{
			"name":        "usage-eks-by-awslbcontroller",
			"namespace":   "default",
			"annotations": object{resourceNameAnnotation: usageName},
		},
	}
}

func ready() []object {
	return []object{condition("Synced", "True", "ReconcileSuccess"), condition("Ready", "True", "Available")}
}

func notReady() []object {
	return []object{condition("Synced", "True", "ReconcileSuccess"), condition("Ready", "False", "Creating")}
}

func condition(conditionType, status, reason string) object {
	return object{
		"type":               conditionType,
		"status":             status,
		"reason":             reason,
		"lastTransitionTime": "2025-08-13T17:25:33Z",
	}
}
