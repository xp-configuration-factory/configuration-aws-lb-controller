"""
Composition tests of AWSLBController.

They pin the identity, the name and the spec of the three resources the function composes, and the status it writes on the
XR. The expectations are plain objects, not the generated models, so that no model default ends up in them, and `_exactly`
also fails on a field nobody expects.
"""

import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import policy

# The object with these fields and no others.
_exactly = lambda fields: {str:} -> {str:} {
    fields | {"(sort(keys(@)))" = sorted([key for key in fields])}
}

# The composition-resource-name is what ties a resource that exists to the function's output.
_metadata = lambda name: str -> {str:} {
    {
        annotations = {"crossplane.io/composition-resource-name" = name}
        "(annotations.\"crossplane.io/external-name\" == null)" = True
    }
}

# The expected resource with its metadata.name: that of the observed resource with the same composition-resource-name, or
# without one the name Crossplane generates, `<XR>-` and 12 characters.
_named = lambda resource: {str:}, xrName: str, observed: [{str:}] -> {str:} {
    _key = "crossplane.io/composition-resource-name"
    _kept = [o.metadata.name for o in observed if o.metadata.annotations[_key] == resource.metadata.annotations[_key]]
    resource | {
        metadata: {name = _kept[0]} if _kept else {
            "(starts_with(name, '${xrName}-'))" = True
            "(length(name))" = len(xrName) + 13
        }
    }
}

_xr = lambda name: str, namespace: str, parameters: {str:} -> {str:} {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "AWSLBController"
        metadata = {name = name, namespace = namespace}
        spec.parameters = parameters
    }
}

# The PodIdentity: `parameters` are those that depend on the XR.
_podIdentity = lambda parameters: {str:} -> {str:} {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "PodIdentity"
        metadata = _metadata("podidentity")
        spec = _exactly({
            parameters = _exactly(parameters | {
                serviceAccount = _exactly({
                    name = "aws-load-balancer-controller"
                    namespace = "kube-system"
                })
                inlinePolicy = [_exactly({
                    name = "aws-lb-controller-policy"
                    policy = policy.document
                })]
            })
        })
    }
}

_defaultChart = {
    name = "aws-load-balancer-controller"
    repository = "https://aws.github.io/eks-charts"
    version = "1.8.3"
}

# The Release: `values` are those besides the service account, `spec` the fields that depend on the XR.
_release = lambda chart: {str:}, values: {str:}, spec: {str:} -> {str:} {
    {
        apiVersion = "helm.m.crossplane.io/v1beta1"
        kind = "Release"
        # The external name is the name of the Helm release in the cluster: another one would install a second controller.
        metadata.annotations = {
            "crossplane.io/composition-resource-name" = "helmrelease"
            "crossplane.io/external-name" = "helmrelease"
        }
        spec = _exactly(spec | {
            forProvider = _exactly({
                chart = _exactly(chart)
                namespace = "kube-system"
                values = _exactly(values | {
                    serviceAccount = _exactly({name = "aws-load-balancer-controller"})
                })
            })
            rollbackLimit = 3
        })
    }
}

# The Usage is the same for every XR.
_usage = {
    apiVersion = "protection.crossplane.io/v1beta1"
    kind = "Usage"
    metadata = _metadata("usage-eks-by-awslbcontroller")
    spec = _exactly({
        replayDeletion = True
        by = _exactly({
            apiVersion = "helm.m.crossplane.io/v1beta1"
            kind = "Release"
            resourceSelector = _exactly({matchControllerRef = True})
        })
        of = _exactly({
            apiVersion = "aws.platform.upbound.io/v1alpha1"
            kind = "EKS"
            resourceSelector = _exactly({
                matchLabels = _exactly({"platform.upbound.io/deletion-ordering" = "enabled"})
            })
        })
    })
}

# The PodIdentity as the cluster has it. It is only observed with a name and in the XR's namespace. Its region is no XR's
# here: the function must read nothing but its status.
_observedPodIdentity = lambda status: {str:} -> {str:} {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "PodIdentity"
        metadata = {
            name = "podidentity"
            namespace = "default"
            annotations = {"crossplane.io/composition-resource-name" = "podidentity"}
        }
        spec.parameters = {
            region = "eu-central-1"
            serviceAccount = {
                name = "aws-load-balancer-controller"
                namespace = "kube-system"
            }
        }
        status = status
    }
}

# The Release and the Usage as the cluster has them under the names that the function once gave them. provider-helm has set
# the external name of the Release to its name.
_observedRelease = {
    apiVersion = "helm.m.crossplane.io/v1beta1"
    kind = "Release"
    metadata = {
        name = "helmrelease"
        namespace = "default"
        annotations = {
            "crossplane.io/composition-resource-name" = "helmrelease"
            "crossplane.io/external-name" = "helmrelease"
        }
    }
}
_observedUsage = {
    apiVersion = "protection.crossplane.io/v1beta1"
    kind = "Usage"
    metadata = {
        name = "usage-eks-by-awslbcontroller"
        namespace = "default"
        annotations = {"crossplane.io/composition-resource-name" = "usage-eks-by-awslbcontroller"}
    }
}

_condition = lambda conditionType: str, status: str, reason: str -> {str:} {
    {
        type = conditionType
        status = status
        reason = reason
        lastTransitionTime = "2025-08-13T17:25:33Z"
    }
}

_ready = [_condition("Synced", "True", "ReconcileSuccess"), _condition("Ready", "True", "Available")]
_notReady = [_condition("Synced", "True", "ReconcileSuccess"), _condition("Ready", "False", "Creating")]

# The status of the XR: next to the conditions, which Crossplane writes, these fields and no others, not even as null.
_status = lambda fields: {str:} -> {str:} {
    fields | {"(sort(keys(@)))" = sorted(["conditions"] + [key for key in fields])}
}

# The three resources, and with three references on the XR no fourth one. `status` is what the function writes on the XR.
_test = lambda name: str, xrName: str, input: {str:}, observed: [{str:}], podIdentity: {str:}, release: {str:}, status: {str:} = {} -> any {
    metav1alpha1.CompositionTest{
        metadata.name = name
        spec = {
            compositionPath = "apis/awslbcontrollers/composition.yaml"
            xrdPath = "apis/awslbcontrollers/definition.yaml"
            timeoutSeconds = 60
            validate = False
            observedResources = observed
            assertResources = [
                {
                    apiVersion = "aws.platform.upbound.io/v1alpha1"
                    kind = "AWSLBController"
                    metadata.name = xrName
                    spec.crossplane = {"(length(resourceRefs))" = 3}
                    status = _status(status)
                }
                _named(podIdentity, xrName, observed)
                _named(release, xrName, observed)
                _named(_usage, xrName, observed)
            ]
            **input
        }
    }
}

# A test of the parameters of an XR.
_parametersTest = lambda name: str, parameters: {str:}, observed: [{str:}], podIdentity: {str:}, release: {str:}, status: {str:} = {} -> any {
    _test(name, name, {xr = _xr(name, "default", parameters)}, observed, podIdentity, release, status)
}

# What the smallest XR, `helm: {}`, renders before the PodIdentity reports anything.
_minimalPodIdentity = {
    providerConfigName = "default"
    region = "us-west-2"
}
_minimalRelease = _release(_defaultChart, {replicaCount = 0}, {managementPolicies = ["*"]})

items = [
    # The example, with a PodIdentity that is Ready and reports its cluster and its role.
    _test(
        "test-awslbcontroller"
        "configuration-aws-lb-controller"
        {xrPath = "examples/awslbcontroller/example.yaml"}
        [_observedPodIdentity({
            conditions = _ready
            podIdentity = {
                clusterName = "configuration-aws-lb-controller-c8ck8"
                roleArn = "arn:aws:iam::123456789012:role/configuration-aws-lb-controller-x7k2p"
            }
        })]
        _podIdentity({
            providerConfigName = "default"
            region = "us-west-2"
            clusterNameSelector = _exactly({
                matchLabels = _exactly({"crossplane.io/composite" = "configuration-aws-lb-controller"})
            })
        })
        _release(
            _defaultChart
            {
                clusterName = "configuration-aws-lb-controller-c8ck8"
                replicaCount = 2
                vpcId = "vpc-12345678"
            }
            {
                managementPolicies = ["*"]
                providerConfigRef = _exactly({kind = "ProviderConfig", name = "configuration-aws-lb-controller"})
            }
        )
        {
            clusterName = "configuration-aws-lb-controller-c8ck8"
            roleArn = "arn:aws:iam::123456789012:role/configuration-aws-lb-controller-x7k2p"
        }
    )

    # The release follows the status of the PodIdentity: the cluster name as soon as it is known, the replicas once Ready.
    # So does the status of the XR: each field as soon as the PodIdentity reports it, which has a null until then.
    _parametersTest("minimal", {helm = {}}, [], _podIdentity(_minimalPodIdentity), _minimalRelease)
    _parametersTest(
        "podidentity-without-status"
        {helm = {}}
        [_observedPodIdentity({})]
        _podIdentity(_minimalPodIdentity)
        _minimalRelease
    )
    _parametersTest(
        "podidentity-reports-nothing-yet"
        {helm = {}}
        [_observedPodIdentity({
            conditions = _notReady
            podIdentity = {clusterName = None, roleArn = None}
        })]
        _podIdentity(_minimalPodIdentity)
        _minimalRelease
    )
    _parametersTest(
        "podidentity-not-ready"
        {helm = {}}
        [_observedPodIdentity({
            conditions = _notReady
            podIdentity = {clusterName = "cluster-not-ready", roleArn = None}
        })]
        _podIdentity(_minimalPodIdentity)
        _release(_defaultChart, {clusterName = "cluster-not-ready", replicaCount = 0}, {managementPolicies = ["*"]})
        {clusterName = "cluster-not-ready"}
    )
    _parametersTest(
        "podidentity-without-cluster-name"
        {helm = {}}
        [_observedPodIdentity({
            conditions = _notReady
            podIdentity = {clusterName = None, roleArn = "arn:aws:iam::123456789012:role/role-only"}
        })]
        _podIdentity(_minimalPodIdentity)
        _minimalRelease
        {roleArn = "arn:aws:iam::123456789012:role/role-only"}
    )
    _parametersTest(
        "podidentity-ready-without-cluster-name"
        {helm = {}}
        [_observedPodIdentity({conditions = _ready})]
        _podIdentity(_minimalPodIdentity)
        _release(_defaultChart, {replicaCount = 2}, {managementPolicies = ["*"]})
    )

    # Resources that exist under fixed names keep them. Without observed resources, as in "minimal", all three names are
    # generated from the XR's, so that a namespace holds more than one AWSLBController.
    _parametersTest(
        "existing-names"
        {helm = {}}
        [_observedPodIdentity({}), _observedRelease, _observedUsage]
        _podIdentity(_minimalPodIdentity)
        _minimalRelease
    )

    # Each way to name the cluster is for the PodIdentity alone: the release takes the name from its status.
    _parametersTest(
        "cluster-name"
        {helm = {}, clusterName = "cluster-by-name"}
        []
        _podIdentity(_minimalPodIdentity | {clusterName = "cluster-by-name"})
        _minimalRelease
    )
    _parametersTest(
        "cluster-name-ref"
        {
            helm = {}
            clusterNameRef = {
                name = "cluster-by-ref"
                policy = {resolution = "Optional", resolve = "Always"}
            }
        }
        []
        _podIdentity(_minimalPodIdentity | {
            clusterNameRef = _exactly({
                name = "cluster-by-ref"
                policy = _exactly({resolution = "Optional", resolve = "Always"})
            })
        })
        _minimalRelease
    )
    _parametersTest(
        "cluster-name-selector"
        {
            helm = {}
            clusterNameSelector = {
                matchControllerRef = False
                matchLabels = {team = "edge", tier = "blue"}
                policy = {resolution = "Optional", resolve = "IfNotPresent"}
            }
        }
        []
        _podIdentity(_minimalPodIdentity | {
            clusterNameSelector = _exactly({
                matchControllerRef = False
                matchLabels = _exactly({team = "edge", tier = "blue"})
                policy = _exactly({resolution = "Optional", resolve = "IfNotPresent"})
            })
        })
        _minimalRelease
    )
    _parametersTest(
        "cluster-name-all-three-ways"
        {
            helm = {}
            clusterName = "cluster-one"
            clusterNameRef.name = "cluster-two"
            clusterNameSelector.matchLabels = {cluster = "three"}
        }
        []
        _podIdentity(_minimalPodIdentity | {
            clusterName = "cluster-one"
            clusterNameRef = _exactly({name = "cluster-two"})
            clusterNameSelector = _exactly({
                matchLabels = _exactly({cluster = "three"})
            })
        })
        _minimalRelease
    )

    # Every other parameter at a value that is neither its default nor the example's.
    _test(
        "every-parameter"
        "ingress"
        {
            xr = _xr("ingress", "team-a", {
                region = "eu-north-1"
                vpcId = "vpc-0a1b2c3d"
                managementPolicies = ["Observe"]
                providerConfigName = "other"
                helm = {
                    providerConfigName = "other-cluster"
                    chart = {
                        name = "other-chart"
                        repo = "https://charts.example.org"
                        version = "1.9.0"
                    }
                }
            })
        }
        []
        _podIdentity({
            managementPolicies = ["Observe"]
            providerConfigName = "other"
            region = "eu-north-1"
        })
        _release(
            {
                name = "other-chart"
                repository = "https://charts.example.org"
                version = "1.9.0"
            }
            {replicaCount = 0, vpcId = "vpc-0a1b2c3d"}
            {
                managementPolicies = ["Observe"]
                providerConfigRef = _exactly({kind = "ProviderConfig", name = "other-cluster"})
            }
        )
    )

    # A chart that is written in part keeps the default name and repository. Its version has no default: without one, Helm
    # takes the newest. "minimal" has the defaults of an XR that writes no chart.
    _parametersTest(
        "chart-version-only"
        {helm.chart.version = "1.9.0"}
        []
        _podIdentity(_minimalPodIdentity)
        _release(
            {
                name = "aws-load-balancer-controller"
                repository = "https://aws.github.io/eks-charts"
                version = "1.9.0"
            }
            {replicaCount = 0}
            {managementPolicies = ["*"]}
        )
    )
    _parametersTest(
        "chart-without-version"
        {
            helm.chart = {
                name = "mirrored-chart"
                repo = "https://mirror.example.org"
            }
        }
        []
        _podIdentity(_minimalPodIdentity)
        _release(
            {
                name = "mirrored-chart"
                repository = "https://mirror.example.org"
            }
            {replicaCount = 0}
            {managementPolicies = ["*"]}
        )
    )

    # An empty value is left out or replaced by the default, but for the region and the PodIdentity's managementPolicies.
    _parametersTest(
        "empty-values"
        {
            region = ""
            vpcId = ""
            clusterName = ""
            clusterNameSelector = {}
            managementPolicies = []
            providerConfigName = ""
            helm.providerConfigName = ""
        }
        []
        _podIdentity({
            managementPolicies = []
            providerConfigName = "default"
            region = ""
        })
        _minimalRelease
    )
]
