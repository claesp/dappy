# Entry table pagination

## Covered pages

Dappy paginates every page that shows LDAP entries in a table:

- People
- Devices
- Directory
- Structure

Each page requests at most 50 entries from the directory server. The browser receives only the current page. Previous and Next are normal links. Dappy shows a link only when that page is available. No JavaScript is used.

## LDAP paging

Dappy uses the LDAP paged-results control from RFC 2696. An LDAP paging cookie can be valid only on the connection that created it. A web request does not keep an LDAP connection open.

For this reason, Dappy sends an opaque page cursor to the browser. When a later page is requested, Dappy opens one LDAP connection and replays the earlier LDAP pages on that connection. It keeps only the requested page in memory.

This design has bounded memory use. A later page needs more LDAP requests than an earlier page. A future tree and search design should prefer narrow LDAP search bases so users do not need to move through many pages.

## Page totals

The LDAP server can return an estimated total with its paging response. Dappy shows the total when it is present. Some servers, including the current development server, return zero. Dappy then shows the page number and number of displayed entries without a total.

Starting a new search removes the old cursor and returns to page 1.
