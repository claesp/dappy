# Dappy logo

## Purpose

The logo must identify Dappy at small interface sizes. It must also describe the product without using a server vendor symbol.

## Design

The outer shape is a rounded dark tile. Its soft corners follow the clear marks used in Nordic public signs. It is not a copy of a historic symbol.

The selected direction comes from concept C5. Two opposing curves represent Nordic coves and a balanced exchange of directory information. The mark is abstract and does not draw a literal tree.

The main stroke has a white-to-grey gradient that refers to silver, snow, and winter light. The SVG contains no accent color. CSS adds one bright purple current when the interface displays the mark. A wider black curve behind the current makes its outline.

## Construction

The mark follows these rules:

- One cove curve is rotated 180 degrees to make the second curve.
- Both cove curves use the same control points and stroke width.
- All line ends are round.
- The white curves are scaled inward to keep black space around the symbol.
- CSS uses one purple curve, not a closed purple shape.
- A larger black curve outlines the purple accent.
- The complete symbol is centered by its visible weight, not only by its path bounds.

## Use

The source file is `internal/web/static/dappy-mark.svg`. The interface uses it as the brand mark on the sign-in page, desktop navigation, and small-screen navigation.

Keep clear space around the tile. Do not add another accent color. Do not make the main curves thinner. The mark must remain readable at 34 pixels.
