Feature: Businesses sponsor a local placement while renters browse for free
  Scenario: Only an approved paid placement appears in the agreed city
    Given a business requests advertising in Baltimore
    Then Baltimore has 0 sponsored placements
    When staff records the paid invoice for Baltimore
    Then Baltimore has 1 sponsored placement
    And Annapolis has 0 sponsored placements
    And the sponsorship leaves the landlord directory empty
    When staff stops the placement
    Then Baltimore has 0 sponsored placements

  Scenario: Advertising inquiries are private
    Given a business requests advertising in Baltimore
    When a visitor requests the advertising inbox
    Then the service denies staff access
