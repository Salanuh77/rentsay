Feature: Landlord photo albums
  Scenario: Find a documented photo outside the first portfolio page
    Given a landlord with fifty-one documented property relationships
    And only its last property has a licensed photograph
    When I open that landlord's photo album
    Then the album shows that building with the photographer and source

  Scenario: Find the mapped location when the portfolio has no photographs
    Given a landlord with fifty-one documented property relationships
    When I open that landlord's photo album
    Then the photo album is empty
    When I open that landlord's mapped-property album
    Then I can page through fifty-one mapped property addresses
