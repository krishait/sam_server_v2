package handler

import "samnet/internal/uproto"

// mail_reputation.go (2026-12-07): reputation attached to mail. The original
// ctrl (GMMailCallback::ConstructMail, IWEB MailToPlayer reputation_id /
// reputation) stores it in AttachExp as id<<32 | value with attribute 0x40;
// the original gamedb DBGetMailAttach / DBGetAllMailAttach hand it to GS as
// ReputationInfo instead of experience.
func mailReputation(m *uproto.Mail) (uproto.ReputationInfo, bool) {
	if m.Header.Attribute&mailAttrAttachRep == 0 || m.AttachExp == 0 {
		return uproto.ReputationInfo{}, false
	}
	return uproto.ReputationInfo{ReputationId: int32(m.AttachExp >> 32), Reputation: int32(m.AttachExp)}, true
}
