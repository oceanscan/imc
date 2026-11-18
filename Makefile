##############################################################################
# Copyright (C) 2007-2016 Laboratório de Sistemas e Tecnologia Subaquática   #
# Departamento de Engenharia Electrotécnica e de Computadores                #
# Rua Dr. Roberto Frias, 4200-465 Porto, Portugal                            #
##############################################################################
# Author: Ricardo Martins                                                    #
##############################################################################

XML := IMC.xml
XSD := IMC.xsd

validate:
	@echo "* Validating $(XSD)..."
	@xmllint -noout -schema 'http://www.w3.org/2001/XMLSchema.xsd' $(XSD)
	@echo "* Validating $(XML)..."
	@xmllint -noout $(XML)
	@echo "* Validating $(XML) against $(XSD)..."
	@xmllint -noout -schema $(XSD) $(XML)

doc:
	@echo "* Generating documentation in doc/reference..."
	@cd doc && go run . -repo ..

doc-versions:
	@echo "* Generating documentation of the working tree and every tag in doc/reference..."
	@cd doc && go run . -repo .. -versions

check:
	@cd doc && go run . -check -xml ../IMC.xml

doc-test:
	@cd doc && go vet . && go test .

clean:
	@echo "* Cleaning documentation..."
	@$(RM) -rf doc/reference

.PHONY: validate check doc doc-versions doc-test clean
