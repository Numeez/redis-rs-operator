package controller

import (
	"fmt"

	"github.com/Numeez/redis-rs-operator/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
)

const (
	redisPort   = 6969
	metricsPort = 9001
	dataVolume  = "data"
	dataPath    = "/data"
)

func labelsFor(rr *v1alpha1.RedisRS) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":     "redis-rs",
		"app.kubernetes.io/instance": rr.Name,
	}
}

func headlessService(rr *v1alpha1.RedisRS) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: v1.ObjectMeta{
			Name:      rr.Name + "-headless",
			Namespace: rr.Namespace,
			Labels:    labelsFor(rr),
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Selector:  labelsFor(rr),
			Ports: []corev1.ServicePort{
				{
					Name:       "redis",
					Port:       6969,
					TargetPort: intstr.FromString("redis"),
				},
			},
		},
	}

}

func service(rr *v1alpha1.RedisRS) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: v1.ObjectMeta{
			Name:      rr.Name,
			Namespace: rr.Namespace,
			Labels:    labelsFor(rr),
		},
		Spec: corev1.ServiceSpec{
			Selector: labelsFor(rr),
			Ports: []corev1.ServicePort{
				{
					Name:       "redis",
					Port:       6969,
					TargetPort: intstr.FromString("redis"),
				},
				{
					Name:       "metrics",
					Port:       9001,
					TargetPort: intstr.FromString("metrics"),
				},
			},
		},
	}
}

func statefulSet(rr *v1alpha1.RedisRS) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{
		ObjectMeta: v1.ObjectMeta{
			Name:      rr.Name,
			Namespace: rr.Namespace,
			Labels:    labelsFor(rr),
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas:    ptr.To(int32(1)),
			ServiceName: rr.Name + "-headless",
			Selector:    &v1.LabelSelector{MatchLabels: labelsFor(rr)},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: v1.ObjectMeta{Labels: labelsFor(rr)},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{redisContainer(rr)},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: v1.ObjectMeta{Name: dataVolume},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: rr.Spec.Storage,
							},
						},
					},
				},
			},
		},
	}
}

func redisContainer(rr *v1alpha1.RedisRS) corev1.Container {
	healthz := corev1.ProbeHandler{
		HTTPGet: &corev1.HTTPGetAction{
			Path: "/healthz",
			Port: intstr.FromString("metrics"),
		},
	}

	return corev1.Container{
		Name:            "redis-rs",
		Image:           rr.Spec.Image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Ports: []corev1.ContainerPort{
			{Name: "redis", ContainerPort: redisPort},
			{Name: "metrics", ContainerPort: metricsPort},
		},
		Env: []corev1.EnvVar{
			{Name: "REDIS_RS_BIND", Value: fmt.Sprintf("0.0.0.0:%d", redisPort)},
			{Name: "REDIS_RS_METRICS_BIND", Value: fmt.Sprintf("0.0.0.0:%d", metricsPort)},
			{Name: "REDIS_RS_DATA_DIR", Value: dataPath},
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: dataVolume, MountPath: dataPath},
		},
		ReadinessProbe: &corev1.Probe{
			ProbeHandler:  healthz,
			PeriodSeconds: 10,
		},
		LivenessProbe: &corev1.Probe{
			ProbeHandler:     healthz,
			PeriodSeconds:    10,
			FailureThreshold: 3,
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("256Mi"),
			},
		},
	}
}
