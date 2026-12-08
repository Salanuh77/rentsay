Feature: Rate a property's conditions separately from the landlord
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states
    And I have registered a pseudonymous account

  Scenario: Only published ratings contribute to the linked property's category averages
    When I score the Maryland building's noise 2 and plumbing 5 on my four-star landlord review
    Then the review is pending
    When I open the Maryland property
    Then the property has no published category scores
    And the building shows 0 published tenant experiences
    When a moderator publishes my review
    And I open the Maryland property
    Then the property shows noise 2 and plumbing 5 from one published tenant each
    And the building shows 1 published tenant experience
    When I open the other property
    Then the property has no published category scores
    And the building shows 0 published tenant experiences
    When I open the Maryland landlord profile
    Then my public review shows my alias and four-star category score
    And my review links the property and separates its noise score from landlord maintenance
    When a moderator rejects my review
    And I open the Maryland property
    Then the property has no published category scores
    And the building shows 0 published tenant experiences

  Scenario: Each property category counts only the tenants who answered it
    When I score the Maryland building's noise 2 and plumbing 5 on my four-star landlord review
    And a moderator publishes my review
    And another tenant submits a two-star landlord review with only a four-star property noise score
    And a moderator publishes my review
    And I open the Maryland property
    Then property noise averages 3 from two tenants and plumbing averages 5 from one
    When I open the Maryland landlord profile
    Then the landlord averages 3 from two overall reviews

  Scenario: Property opinions require a matching landlord and property
    When I score the unrelated property on my Maryland landlord review
    Then the service returns HTTP 422
    And no reviews are stored

  Scenario: A tenant must select a property before rating its conditions
    When I score property noise without selecting a building
    Then the service returns HTTP 400
    And no reviews are stored

  Scenario: Moderated amenity ratings follow the original rental address on its landlord profile
    When I rate laundry 3 and internet 5 on my Maryland property review
    And I open the Maryland property
    Then the property has no published category scores
    When a moderator publishes my review
    And I open the Maryland landlord profile
    Then my published amenity ratings identify the reviewed Maryland street address
    When a moderator rejects my review
    And I open the Maryland property
    Then the property has no published category scores
