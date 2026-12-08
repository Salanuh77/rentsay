Feature: Operators establish identity and ownership with reviewed evidence
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states
    And I have registered a pseudonymous account

  Scenario: Merge and split preserve individual review attribution
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And staff confirm the two profiles belong to the same company
    Then the Maryland profile links to the Oregon profile
    When staff split the profiles after new evidence
    Then the Maryland profile has no linked identities
    When I open the Maryland landlord profile
    Then my public review shows my alias and four-star category score
    When I open the successor profile
    Then the unrated profile has zero reviews and no average

  Scenario: New owner profiles require source-backed staff action
    When I request a profile for a missing landlord
    And staff approve an ownership record from a rental register
    Then the reviewed owner has one property and verified source attribution
    And the profile case is resolved

  Scenario: A directory visitor cannot approve a same-name identity match
    When I try to confirm an identity match with my tenant session
    Then the service returns HTTP 403
    And the Maryland profile has no linked identities

  Scenario: Disabled private storage leaves tenant reviews and public evidence state intact
    When I submit a four-star Maryland review
    And I attach redacted evidence while private storage is disabled
    Then the service returns HTTP 503
    And the review has no verification record
    And exactly one review is stored
