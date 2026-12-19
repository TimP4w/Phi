import React from 'react'
import { Si1password, SiGit, SiHelm, SiPrometheus } from '@icons-pack/react-simple-icons'
import { Package, Map as MapIcon, FileDown } from 'lucide-react'
import KustomizationLogo from '../../assets/kustomization-logo'
import SvgCronjob from '../../assets/cronjob'
import SvgDeploy from '../../assets/deploy'
import SvgPod from '../../assets/pod'
import SvgIng from '../../assets/ing'
import SvgNs from '../../assets/ns'
import SvgRs from '../../assets/rs'
import SvgSvc from '../../assets/svc'
import SvgEp from '../../assets/ep'
import SvgSa from '../../assets/sa'
import SvgPv from '../../assets/pv'
import SvgPvc from '../../assets/pvc'
import SvgVol from '../../assets/vol'
import SvgJob from '../../assets/job'
import SvgSecret from '../../assets/secret'
import SvgSts from '../../assets/sts'
import SvgCm from '../../assets/cm'
import SvgRole from '../../assets/role'
import SvgRb from '../../assets/rb'
import SvgNetpol from '../../assets/netpol'
import SvgDs from '../../assets/ds'

import {
  CORE,
  APPS,
  BATCH,
  NETWORKING,
  DISCOVERY,
  RBAC,
  FLUX_KUSTOMIZE,
  FLUX_HELM,
  FLUX_SOURCE,
  LONGHORN,
  MONITORING,
  ONEPASSWORD,
} from '../../../core/fluxTree/constants/apiGroups.const'
import { RESOURCE_TYPE } from '../../../core/fluxTree/constants/resources.const'
import { GroupKind, groupKindKey } from '../../../core/fluxTree/models/groupKind'

const registry = new Map<string, React.ReactNode>()

function register(group: string, kind: string, icon: React.ReactNode): void {
  registry.set(groupKindKey({ group, kind }), icon)
}

register(FLUX_KUSTOMIZE, RESOURCE_TYPE.KUSTOMIZATION, <KustomizationLogo />)
register(FLUX_HELM, RESOURCE_TYPE.HELM_RELEASE, <SiHelm size={32} />)
register(FLUX_SOURCE, RESOURCE_TYPE.OCI_REPOSITORY, <Package size={32} />)
register(FLUX_SOURCE, RESOURCE_TYPE.GIT_REPOSITORY, <SiGit size={32} />)
register(FLUX_SOURCE, RESOURCE_TYPE.HELM_CHART, <MapIcon size={24} />)
register(FLUX_SOURCE, RESOURCE_TYPE.HELM_REPOSITORY, <FileDown size={32} />)
register(FLUX_SOURCE, RESOURCE_TYPE.BUCKET, <span style={{ fontSize: 22 }}>🪣</span>)
register(BATCH, RESOURCE_TYPE.CRONJOB, <SvgCronjob width={32} height={32} />)
register(BATCH, RESOURCE_TYPE.JOB, <SvgJob width={32} height={32} />)
register(APPS, RESOURCE_TYPE.DEPLOYMENT, <SvgDeploy width={32} height={32} />)
register(APPS, RESOURCE_TYPE.REPLICASET, <SvgRs width={32} height={32} />)
register(APPS, RESOURCE_TYPE.STATEFULSET, <SvgSts width={32} height={32} />)
register(APPS, RESOURCE_TYPE.DAEMONSET, <SvgDs width={32} height={32} />)
register(CORE, RESOURCE_TYPE.POD, <SvgPod width={32} height={32} />)
register(CORE, RESOURCE_TYPE.NAMESPACE, <SvgNs width={32} height={32} />)
register(CORE, RESOURCE_TYPE.SERVICE, <SvgSvc width={32} height={32} />)
register(CORE, RESOURCE_TYPE.SERVICEACCOUNT, <SvgSa width={32} height={32} />)
register(CORE, RESOURCE_TYPE.ENDPOINTS, <SvgEp width={32} height={32} />)
register(CORE, RESOURCE_TYPE.PV, <SvgPv width={32} height={32} />)
register(CORE, RESOURCE_TYPE.PVC, <SvgPvc width={32} height={32} />)
register(CORE, RESOURCE_TYPE.SECRET, <SvgSecret width={32} height={32} />)
register(CORE, RESOURCE_TYPE.CONFIGMAP, <SvgCm width={32} height={32} />)
register(NETWORKING, RESOURCE_TYPE.INGRESS, <SvgIng width={32} height={32} />)
register(NETWORKING, RESOURCE_TYPE.NETWORKPOLICY, <SvgNetpol width={32} height={32} />)
register(DISCOVERY, RESOURCE_TYPE.ENDPOINTSLICE, <SvgEp width={32} height={32} />)
register(RBAC, RESOURCE_TYPE.ROLE, <SvgRole width={32} height={32} />)
register(RBAC, RESOURCE_TYPE.ROLEBINDING, <SvgRb width={32} height={32} />)
register(LONGHORN, RESOURCE_TYPE.VOLUME, <SvgVol width={32} height={32} />)
register(ONEPASSWORD, RESOURCE_TYPE.ONEPASWORDITEM, <Si1password size={32} />)
register(MONITORING, RESOURCE_TYPE.SERVICEMONITOR, <SiPrometheus size={32} />)
register(MONITORING, RESOURCE_TYPE.PODMONITOR, <SiPrometheus size={32} />)
register(MONITORING, RESOURCE_TYPE.ALERTMANAGERCONFIG, <SiPrometheus size={32} />)
register(MONITORING, RESOURCE_TYPE.PROMETHEUSRULE, <SiPrometheus size={32} />)
register(MONITORING, RESOURCE_TYPE.PROMETHEUS, <SiPrometheus size={32} />)

export function lookupIcon(gk: GroupKind): React.ReactNode | undefined {
  return registry.get(groupKindKey(gk))
}
