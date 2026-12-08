Feature: Tenant review integrity under moderation and concurrent submissions
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states
    And I have registered a pseudonymous account

  Scenario: Two concurrent submissions for overlapping dates produce one review
    When I submit overlapping Maryland tenancies concurrently
    Then one submission succeeds and one is a duplicate
    And exactly one review is stored

  Scenario: A new owner cannot be reviewed for a tenancy before ownership
    When another landlord takes over the Maryland property
    And I review the successor for a tenancy ending before the transfer
    Then the service returns HTTP 422
    And no reviews are stored

  Scenario: Official responses get independent moderation
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And a verified Maryland representative responds to my review
    And I open the Maryland landlord profile
    Then the public review has no landlord response
    When a moderator approves the representative response
    And I open the Maryland landlord profile
    Then the representative response accompanies my original review

  Scenario: Retrying a staff decision preserves one audit event and one rating
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And a moderator publishes my review
    And I open the Maryland landlord profile
    Then my public review shows my alias and four-star category score
    And there is one publication audit event

  Scenario: A confirmed private verification appears only as a public badge
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And staff confirm private tenancy verification
    And I open the Maryland landlord profile
    Then the public review is verified
    And private tenancy and account fields are absent

  Scenario: A resolved dispute leaves a staff audit trail
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And I dispute the published review
    And staff resolve the submitted dispute
    Then the closed dispute has a moderation audit event
