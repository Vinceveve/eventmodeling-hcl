# Actors as roles: the role data of a roles book, and an actor group.

actor "link_signer" {
  title            = "Link signer"
  description      = "Signs the request of the site link."
  tags             = ["side:client"]
  auth_required    = true
  designated_by    = "The client, in the contract."
  also_acts_in     = [workflow.open_link]
  rights           = ["Approves the request on the device."]
  cannot           = ["Open the link alone."]
  may_also_be      = [actor.client_admin]
  must_not_also_be = [actor.custodian]

  risk {
    description = "Signs a fingerprint that it did not check."
    on          = workflow.sign_request
  }

  risk {
    description = "Loses the device."
  }
}

actor "client_admin" {
  title         = "Administrator"
  auth_required = true
}

actor "custodian" {
  title         = "Custodian"
  auth_required = true
}

actor_group "two_link_signers" {
  title     = "The two link signers"
  tags      = ["side:client"]
  workflows = [workflow.sign_request, workflow.open_link]
  rights    = ["Open the link of the site."]
  cannot    = ["Change the trust keys."]

  member {
    actor = actor.link_signer
    count = 2
  }

  risk {
    description = "The two agree to open a wrong link."
  }
}

actor_group "custodians" {
  title = "The custodians, N of M"

  member {
    actor = actor.custodian
    count = "N of M"
  }
}

hotspot "link_signer_is_custodian" {
  question = "Can a link signer also be a custodian?"
  on       = actor.link_signer
}

hotspot "custodians_count" {
  question = "How many custodians make the quorum?"
  on       = actor_group.custodians
}

bounded_context "site" {
  title = "Site"

  event "request_signed" {
    title = "Request Signed"
  }

  event "link_opened" {
    title = "Link Opened"
  }
}

state_change "sign_request" {
  title = "Sign the request"

  screen "sign" {
    title = "Sign"
    actor = actor.link_signer
    to    = [command.sign]
  }

  command "sign" {
    title = "Sign"
    to    = [event.site.request_signed]
  }
}

state_change "open_link" {
  title = "Open the link"

  command "open" {
    title            = "Open"
    external_trigger = true
    to               = [event.site.link_opened]
  }
}

board {
  workflows = [workflow.sign_request, workflow.open_link]
}
