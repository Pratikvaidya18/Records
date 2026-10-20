// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream A page registry: route name → [component, props]. Root.vue
// spreads this into its PAGES map; org.css styles every page here.
import './org.css';
import Companies from './Companies.vue';
import CompanyForm from './CompanyForm.vue';
import CompanyProfile from './CompanyProfile.vue';
import CompanySettings from './CompanySettings.vue';
import ComplianceProfile from './ComplianceProfile.vue';
import Policies from './Policies.vue';
import WageStructure from './WageStructure.vue';
import CompanyLocations from './CompanyLocations.vue';
import LocationUpload from './LocationUpload.vue';
import LocationDetail from './LocationDetail.vue';
import Jurisdictions from './Jurisdictions.vue';
import Resolver from './Resolver.vue';
import Groups from './Groups.vue';
import Clients from './Clients.vue';
import ClientEngagement from './ClientEngagement.vue';
import Contracts from './Contracts.vue';
import Assignments from './Assignments.vue';
import LayeredApplicability from './LayeredApplicability.vue';
import AudienceCopies from './AudienceCopies.vue';
import EmployeeTransfers from './EmployeeTransfers.vue';
import ContractorCompliance from './ContractorCompliance.vue'; // workstream Y
import ContractCompliance from './ContractCompliance.vue'; // workstream Y
import ContractorPortal from './ContractorPortal.vue'; // workstream Y
import PEContractors from './PEContractors.vue'; // workstream Y
export {default as ChooseClient} from './ChooseClient.vue';

export const ORG_PAGES = {
  ORG01: [Companies], ORG02: [CompanyProfile], 'CL-COMP-02': [CompanyForm], 'CL-COMP-03': [CompanySettings],
  'CL-PROF-01': [ComplianceProfile], 'CL-PROF-02': [ComplianceProfile], 'CL-POL-01': [Policies], 'CL-POL-02': [WageStructure],
  'CL-LOC-01': [CompanyLocations], 'CL-LOC-02': [LocationUpload], 'CL-LOC-03': [LocationDetail], 'CL-LOC-04': [Jurisdictions], 'CL-LOC-05': [Resolver],
  'CL-TEN-01': [Groups], 'CL-TEN-02': [Groups],
  'CL-APP-01': [LayeredApplicability],
  CON01: [Clients], CON02: [ClientEngagement], CTR01: [Contracts], CTR02: [Assignments], CTR03: [AudienceCopies], CTR04: [ContractorCompliance], CTR05: [ContractCompliance], CTR06: [ContractorPortal], CTR07: [PEContractors], 'EMP-TR-01': [EmployeeTransfers],
};
