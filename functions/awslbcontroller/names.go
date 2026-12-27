package main

import "github.com/crossplane/function-sdk-go/resource"

// The composition resource names. Renaming one replaces the live resource: a
// replaced pod identity cuts the controller off from AWS.
const (
	keyPodIdentity  resource.Name = "podidentity"
	keyRelease      resource.Name = "helmrelease"
	keyClusterUsage resource.Name = "usage-eks-by-awslbcontroller"
)

// The service account in the cluster that the controller runs as. The chart
// creates it, and the pod identity gives it the role.
const (
	controllerNamespace      = "kube-system"
	controllerServiceAccount = "aws-load-balancer-controller"
)
