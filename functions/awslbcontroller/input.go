package main

import (
	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	*parameters

	observedPodIdentity observedPodIdentity
}

// observedPodIdentity is what the composed PodIdentity reports. A string is
// empty until it is reported.
type observedPodIdentity struct {
	clusterName string
	roleARN     string
	ready       bool
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	var xr platformawsv1alpha1.AWSLBController
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		return nil, errors.Wrap(err, "cannot convert composite resource")
	}
	p, err := parseParameters(&xr)
	if err != nil {
		return nil, err
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}
	return &input{parameters: p, observedPodIdentity: observePodIdentity(observed)}, nil
}

func observePodIdentity(observed map[resource.Name]resource.ObservedComposed) observedPodIdentity {
	o, ok := observed[keyPodIdentity]
	if !ok {
		return observedPodIdentity{}
	}
	// A field that isn't there, or is null, leaves its string empty.
	clusterName, _ := o.Resource.GetString("status.podIdentity.clusterName")
	roleARN, _ := o.Resource.GetString("status.podIdentity.roleArn")
	return observedPodIdentity{
		clusterName: clusterName,
		roleARN:     roleARN,
		ready:       o.Resource.GetCondition("Ready").Status == "True",
	}
}
