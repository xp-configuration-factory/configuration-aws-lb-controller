package main

import (
	"github.com/crossplane/function-sdk-go/errors"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// parameters are the XR's spec.parameters, as the XR has them: nil is a field it
// doesn't set.
type parameters struct {
	region             *string
	vpcID              *string
	providerConfigName *string // of the AWS resources
	managementPolicies *[]platformawsv1alpha1.AWSLBControllerSpecParametersManagementPoliciesItem

	// The cluster, named in any of three ways.
	clusterName         *string
	clusterNameRef      *platformawsv1alpha1.AWSLBControllerSpecParametersClusterNameRef
	clusterNameSelector *platformawsv1alpha1.AWSLBControllerSpecParametersClusterNameSelector

	helm *platformawsv1alpha1.AWSLBControllerSpecParametersHelm
}

func parseParameters(xr *platformawsv1alpha1.AWSLBController) (*parameters, error) {
	if xr.Spec == nil || xr.Spec.Parameters == nil {
		return nil, errors.New("required but not set: spec.parameters")
	}
	in := xr.Spec.Parameters
	return &parameters{
		region:              in.Region,
		vpcID:               in.VpcID,
		providerConfigName:  in.ProviderConfigName,
		managementPolicies:  in.ManagementPolicies,
		clusterName:         in.ClusterName,
		clusterNameRef:      in.ClusterNameRef,
		clusterNameSelector: in.ClusterNameSelector,
		helm:                in.Helm,
	}, nil
}

// policies converts the management policies to a model's enum type. Missing ones
// stay nil, and an empty list stays an empty list.
func policies[T ~string](p *parameters) *[]T {
	if p.managementPolicies == nil {
		return nil
	}
	out := make([]T, len(*p.managementPolicies))
	for i, m := range *p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}
