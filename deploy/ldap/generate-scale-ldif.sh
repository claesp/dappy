#!/usr/bin/env bash
set -eu

output_file=${1:-}
if [ -z "$output_file" ]; then
	echo "Usage: $0 OUTPUT_FILE" >&2
	exit 2
fi

regions=(nordics americas europe asia-pacific)
divisions=(technology operations creative-services)
departments=(platform security customer-delight)
teams=(red-team blue-team)
shifts=(day-shift after-dark)
first_names=(Anita Ben Seymour Amanda Hugh Ivana Randy Paige Barb Al Dottie Gail Terry Crystal Dee Robin)
last_names=(Bath Dover Butts Kiss Jass Tinkle Bottom Turner Dwyer Fresco Matrix Force Aki Clear Licious Banks)
computer_names=(hot-box thrust-master cheeky-node saucy-terminal blushing-beast velvet-hammer naughty-router spicy-workstation)

write_unit() {
	unit_name=$1
	parent_dn=$2
	{
		echo "dn: ou=$unit_name,$parent_dn"
		echo "objectClass: organizationalUnit"
		echo "ou: $unit_name"
		echo
	}
}

exec 3>&1
exec >"$output_file"
base_dn="dc=example,dc=test"
people_root_dn="ou=people,$base_dn"
computers_root_dn="ou=computers,$base_dn"

person_number=0
for region in "${regions[@]}"; do
	people_region_dn="ou=$region,$people_root_dn"
	computers_region_dn="ou=$region,$computers_root_dn"
	write_unit "$region" "$people_root_dn"
	write_unit "$region" "$computers_root_dn"
	for division in "${divisions[@]}"; do
		people_division_dn="ou=$division,$people_region_dn"
		computers_division_dn="ou=$division,$computers_region_dn"
		write_unit "$division" "$people_region_dn"
		write_unit "$division" "$computers_region_dn"
		for department in "${departments[@]}"; do
			people_department_dn="ou=$department,$people_division_dn"
			computers_department_dn="ou=$department,$computers_division_dn"
			write_unit "$department" "$people_division_dn"
			write_unit "$department" "$computers_division_dn"
			for team in "${teams[@]}"; do
				people_team_dn="ou=$team,$people_department_dn"
				computers_team_dn="ou=$team,$computers_department_dn"
				write_unit "$team" "$people_department_dn"
				write_unit "$team" "$computers_department_dn"
				for shift in "${shifts[@]}"; do
					people_shift_dn="ou=$shift,$people_team_dn"
					computers_shift_dn="ou=$shift,$computers_team_dn"
					write_unit "$shift" "$people_team_dn"
					write_unit "$shift" "$computers_team_dn"
					people_dn="ou=crew,$people_shift_dn"
					computers_dn="ou=machines,$computers_shift_dn"
					write_unit crew "$people_shift_dn"
					write_unit machines "$computers_shift_dn"
					dappy_group_member_dns=()

					for seat in 1 2 3 4 5 6 7; do
						person_number=$((person_number + 1))
						printf -v person_id '%04d' "$person_number"
						first_index=$(((person_number - 1) % ${#first_names[@]}))
						last_index=$((((person_number - 1) / ${#first_names[@]} + seat - 1) % ${#last_names[@]}))
						first_name=${first_names[$first_index]}
						last_name=${last_names[$last_index]}
						uid="person$person_id"
						person_dn="uid=$uid,$people_dn"
						dappy_group_member_dns+=("$person_dn")
						uid_number=$((20000 + person_number))
						computer_index=$(((person_number - 1) % ${#computer_names[@]}))
						computer_prefix=${computer_names[$computer_index]}
						computer_name="$computer_prefix-$person_id"
						network_b=$(((person_number - 1) / 254 + 30))
						network_c=$(((person_number - 1) % 254 + 1))

						{
							echo "dn: $person_dn"
							echo "objectClass: inetOrgPerson"
							echo "objectClass: posixAccount"
							echo "uid: $uid"
							echo "cn: $first_name $last_name"
							echo "sn: $last_name"
							echo "givenName: $first_name"
							echo "displayName: $first_name $last_name"
							echo "mail: $uid@example.test"
							echo "title: Seat $seat mischief specialist"
							echo "departmentNumber: $department"
							echo "uidNumber: $uid_number"
							echo "gidNumber: 10000"
							echo "homeDirectory: /home/$uid"
							echo "loginShell: /bin/bash"
							echo "userPassword: development-only"
							echo "description: $team, $shift, $division, $region"
							echo
							echo "dn: cn=$computer_name,$computers_dn"
							echo "objectClass: device"
							echo "objectClass: ipHost"
							echo "cn: $computer_name"
							echo "ipHostNumber: 10.$network_b.$network_c"
							echo "serialNumber: BLUSH-$person_id"
							echo "owner: $person_dn"
							echo "l: $region / $division / $department / $team / $shift"
							echo "description: Assigned to $first_name $last_name"
							echo
						}
					done
					{
						echo "dn: cn=$shift-members,$people_shift_dn"
						echo "objectClass: groupOfNames"
						echo "cn: $shift-members"
						echo "description: Members of the $shift shift in $team, $department, $division, $region"
						for dappy_member_dn in "${dappy_group_member_dns[@]}"; do
							echo "member: $dappy_member_dn"
						done
						echo
					}
				done
			done
		done
	done
done

echo "Generated $person_number people, $person_number computers, 144 groups, and a seven-level OU hierarchy in $output_file" >&3
