Feature: Rate the landlord responsible during a tenancy
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states
    And I have registered a pseudonymous account

  Scenario: Publish a reviewed experience without disclosing private tenancy details
    When I submit a four-star Maryland review
    Then the review is pending
    When I open the Maryland landlord profile
    Then the unrated profile has zero reviews and no average
    When a moderator publishes my review
    And I open the Maryland landlord profile
    Then my public review shows my alias and four-star category score
    And private tenancy and account fields are absent

  Scenario: Duplicate reviews from the same tenancy stay out of the queue
    When I submit a four-star Maryland review
    And I submit a four-star Maryland review
    Then the service returns HTTP 409
    And exactly one review is stored

  Scenario: A reviewer cannot link an unrelated property to a landlord
    When I review the Maryland landlord with the other landlord's property
    Then the service returns HTTP 422
    And no reviews are stored

  Scenario: Tenant opinions stay with their historical manager
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And another landlord takes over the Maryland property
    And I open the Maryland landlord profile
    Then my public review shows my alias and four-star category score
    When I open the successor profile
    Then the unrated profile has zero reviews and no average

  Scenario: A rejected published review is removed from the average
    When I submit a four-star Maryland review
    And a moderator publishes my review
    And a moderator rejects my review
    And I open the Maryland landlord profile
    Then the unrated profile has zero reviews and no average

  Scenario Outline: Invalid fields fail atomically
    When I submit a review with "<field>" set to "<value>"
    Then the service returns HTTP 400
    And no reviews are stored

    Examples:
      | field       | value      |
      | rating      | 6          |
      | start_month | 2025-21    |
      | end_month   | 2018-01    |
      | body        | too short  |
      | scores      | unknown    |
      | scores      | outofrange |

  Scenario: A tenant cannot publish their own review
    When I submit a four-star Maryland review
    And I try to publish it with my tenant session
    Then the service denies staff access
    When I open the Maryland landlord profile
    Then the unrated profile has zero reviews and no average
