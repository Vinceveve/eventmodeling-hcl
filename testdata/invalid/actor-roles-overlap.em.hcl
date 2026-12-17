# An actor that one person may and must not also be.

actor "link_signer" {
  title            = "Link signer"
  auth_required    = true
  may_also_be      = [actor.custodian]
  must_not_also_be = [actor.custodian]
}

actor "custodian" {
  title         = "Custodian"
  auth_required = true
}

board {
  workflows = []
}
