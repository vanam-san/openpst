package mail

// Security tells what protected an email.
type Security struct {
	Signed    bool   `json:"signed"`
	Encrypted bool   `json:"encrypted"`
	Signer    string `json:"signer"`  // name in the signer's certificate
	Email     string `json:"email"`   // address in the signer's certificate
	Problem   string `json:"problem"` // why the signature is not valid or the email can't be read
}
