Feature: Trust and privacy in tenant submissions
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states

  Scenario: Visitors can browse but must sign in to review
    When I submit a four-star Maryland review
    Then the service returns HTTP 401
    And no reviews are stored

  Scenario: Sessions expire on logout even when the old cookie is replayed
    Given I have registered a pseudonymous account
    When I check my session
    Then my handle is returned
    When I sign out and replay the previous session cookie
    Then the service returns HTTP 401

  Scenario: Login supports a returning tenant
    Given I have registered a pseudonymous account
    When I sign out and log back in
    And I check my session
    Then my handle is returned

  Scenario: Tenant can request a profile for a missing landlord
    Given I have registered a pseudonymous account
    When I request a profile for a missing landlord
    Then a profile request awaits staff review
    And no public landlord profile was created

  Scenario: A tenant can flag an incorrect public association
    Given I have registered a pseudonymous account
    When I request a correction to the Maryland landlord
    Then a correction request awaits staff review

  Scenario: Only an authorized representative can respond to a review
    Given I have registered a pseudonymous account
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And I try to respond as the Maryland landlord
    Then the service returns HTTP 403
