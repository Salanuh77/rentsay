Feature: Tenants verify a private email before contributing
  Scenario: A new account confirms one link and can then suggest a rental
    Given email verification is enabled for new accounts
    When I register with a public handle and a private email
    Then my account requires email confirmation
    And my rental suggestion is held until I confirm
    When the mail worker delivers my confirmation to a test inbox
    And I confirm the link while signed into that account
    Then my account can submit a rental suggestion
    And the same confirmation link is spent

  Scenario: Enabling verification preserves an established account
    Given I registered before email verification was enabled
    When email verification is enabled for new accounts
    Then my account can submit a rental suggestion

  Scenario: The sign-in page knows which methods are configured
    When I request the sign-in options without provider credentials
    Then password registration is available without email and Google is disabled
