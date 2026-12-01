package service

// esigned is a signature with consent to the current wording.
func esigned(name string) Signing {
	return Signing{SignedName: name, ElectronicRecordsConsent: true, ConsentVersion: ESignConsentVersion}
}
