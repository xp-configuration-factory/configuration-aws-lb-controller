package main

// statusOf is the XR's status by field path. A field is left out until the pod
// identity reports its value: the XRD's strings don't take a null.
func statusOf(in *input) map[string]any {
	status := map[string]any{}
	if name := in.observedPodIdentity.clusterName; name != "" {
		status["status.clusterName"] = name
	}
	if arn := in.observedPodIdentity.roleARN; arn != "" {
		status["status.roleArn"] = arn
	}
	return status
}
