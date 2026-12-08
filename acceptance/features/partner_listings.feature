Feature: Authorized rental listings at a reviewed property
  Scenario: A partner's permission governs both landlord and building listing details
    Given two distinct landlords named Cedar Homes manage homes in different states
    And a publisher licenses a studio listing for the Maryland rental
    When I open the Maryland property
    Then I see the licensed studio rent and its publisher
    When I open the Maryland landlord profile
    Then I see the licensed studio rent and its publisher
    When the publisher's listing agreement expires
    And I open the Maryland property
    Then I see no partner listing
    When I open the Maryland landlord profile
    Then I see no partner listing
