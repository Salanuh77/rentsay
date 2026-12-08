Feature: Grow the rental directory through reviewed tenant contributions
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states

  Scenario: A visitor must sign in to suggest a landlord and property
    When I suggest a new landlord and property together
    Then the service returns HTTP 401
    And the proposed landlord and address are absent from public search

  Scenario: Staff can publish a tenant-proposed relationship with its provenance
    Given I have registered a pseudonymous account
    When I suggest a new landlord and property together
    Then my directory suggestion is pending
    And the proposed landlord and address are absent from public search
    And the public cannot read the pending submission
    When I try to approve my own directory suggestion
    Then the service denies staff access
    When staff approves the directory suggestion
    Then the public profile links the suggested property as tenant-submitted
    And its public source proof omits the tenant and private moderation details
    And the approved address is discoverable by property search
    When I submit a review attached to the approved landlord and property
    Then the review is pending

  Scenario: An identical retry shares the original pending suggestion
    Given I have registered a pseudonymous account
    When I suggest a new landlord and property together
    Then my directory suggestion is pending
    When I suggest a new landlord and property together
    Then the replay returns the original suggestion
    And the staff queue contains a single matching suggestion
    And the proposed landlord and address are absent from public search

  Scenario Outline: A tenant can suggest a single record when the other party is unknown
    Given I have registered a pseudonymous account
    When I suggest only a new <record>
    Then my directory suggestion is pending
    When staff approves the standalone suggestion
    Then only the suggested <record> becomes public with no new relationship

    Examples:
      | record   |
      | landlord |
      | property |
